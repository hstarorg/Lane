import {
  lazy,
  Suspense,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
} from "react"
import { Link, useNavigate } from "react-router"
import {
  ArrowLeft,
  Ban,
  Check,
  ChevronDown,
  ChevronUp,
  Clock,
  CloudDownload,
  Info,
  LoaderCircle,
  Pencil,
  Play,
  RefreshCw,
  Rocket,
  RotateCcw,
  Save,
  Settings,
  Square,
  Terminal,
  Trash2,
  X,
} from "lucide-react"
import { Button, buttonVariants } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { getProjectSecretsApi } from "../api"
import { useProjectStore } from "../store-context"
import {
  formatTargetType,
  type Project,
  type Release,
  type ServiceRuntime,
} from "../types"
import {
  EnvSecretsPanel,
  type EnvRow,
  type SecretRow,
} from "./env-secrets-panel"
import { ManifestEditor } from "./manifest-editor"
import { ReleasesPanel } from "./releases-panel"
import {
  ALL_SERVICES,
  ServiceStatusStrip,
  WorkspaceTerminal,
  useProjectRuntime,
} from "./runtime-panel"

const ContainerTerminalDialog = lazy(
  () => import("./container-terminal-dialog"),
)
import { ProjectStateBadge } from "./state-badge"
import { TargetSelect } from "./target-select"

function envRecordToRows(env: Record<string, string>): EnvRow[] {
  return Object.entries(env).map(([key, value], idx) => ({
    id: `${key}-${idx}`,
    key,
    value,
  }))
}

function rowsToEnvRecord(rows: EnvRow[]): Record<string, string> {
  const out: Record<string, string> = {}
  for (const row of rows) {
    const k = row.key.trim()
    if (k) out[k] = row.value
  }
  return out
}

function secretKeysToRows(keys: string[]): SecretRow[] {
  return keys.map((key) => ({ id: `sec-${key}`, key, value: null }))
}

export function ProjectWorkspace({ project }: { project: Project }) {
  const navigate = useNavigate()
  const {
    targets,
    loadProjectReleases,
    getProjectReleases,
    getCurrentRelease,
    updateProjectConfig,
    triggerRelease,
    cancelRelease,
    runRuntimeAction,
    deleteProject,
  } = useProjectStore()

  useEffect(() => {
    void loadProjectReleases(project.name)
  }, [loadProjectReleases, project.name])

  const compatibleTargets = useMemo(
    () => targets.filter((t) => t.target_type === project.target_type),
    [targets, project.target_type],
  )
  const history = getProjectReleases(project.id)
  const currentDeployment = getCurrentRelease(project)

  const [editing, setEditing] = useState(() => project.state === "inactive")
  const [peekTerminalOpen, setPeekTerminalOpen] = useState(false)

  const [manifest, setManifest] = useState(project.manifest_yaml)
  const [envRows, setEnvRows] = useState<EnvRow[]>(() =>
    envRecordToRows(project.env_vars),
  )
  const [secretRows, setSecretRows] = useState<SecretRow[]>(() =>
    secretKeysToRows(project.secret_keys),
  )
  const [serverSecrets, setServerSecrets] = useState<Record<
    string,
    string
  > | null>(null)
  const [panelResetVersion, setPanelResetVersion] = useState(0)
  const [targetId, setTargetId] = useState<number | null>(project.target_id)
  const [namespace, setNamespace] = useState<string>(project.k8s_namespace)

  const [displayName, setDisplayName] = useState(project.display_name)
  const [description, setDescription] = useState(project.description)

  const [notice, setNotice] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [downConfirmOpen, setDownConfirmOpen] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)

  const [selectedService, setSelectedService] = useState<string>(ALL_SERVICES)
  const [execTarget, setExecTarget] = useState<ServiceRuntime | null>(null)
  const [watchedDeployId, setWatchedDeployId] = useState<number | null>(null)
  const [lastAutoOpenedDeployId, setLastAutoOpenedDeployId] = useState<
    number | null
  >(null)

  const {
    services: runtimeServices,
    loading: runtimeLoading,
    error: runtimeError,
    refresh: refreshRuntime,
  } = useProjectRuntime(project.name, project.state)

  const selectedTarget = compatibleTargets.find((t) => t.id === targetId)

  const runningDeployment = useMemo(
    () =>
      history.find((r) => r.status === "pending" || r.status === "running") ??
      null,
    [history],
  )

  if (
    runningDeployment !== null &&
    runningDeployment.id !== lastAutoOpenedDeployId
  ) {
    setLastAutoOpenedDeployId(runningDeployment.id)
    setWatchedDeployId(runningDeployment.id)
    setHistoryOpen(true)
    setEditing(false)
  }

  const latestDeployment = useMemo(() => {
    if (runningDeployment) return runningDeployment
    if (watchedDeployId !== null) {
      return history.find((r) => r.id === watchedDeployId) ?? history[0] ?? null
    }
    return history[0] ?? null
  }, [history, runningDeployment, watchedDeployId])

  // Refresh container/pod strip right after a watched deployment finishes.
  const latestStatus = latestDeployment?.status
  useEffect(() => {
    if (watchedDeployId !== null && latestStatus === "succeeded") {
      void refreshRuntime()
    }
  }, [watchedDeployId, latestStatus, refreshRuntime])

  const secretsDiff = useMemo(() => {
    if (project.target_type !== "kubernetes") {
      return { set: {} as Record<string, string>, remove: [] as string[] }
    }
    const existing = new Set(project.secret_keys)
    const currentKeys = new Set<string>()
    const set: Record<string, string> = {}

    for (const row of secretRows) {
      const key = row.key.trim()
      if (!key) continue
      currentKeys.add(key)
      if (row.value === null) continue
      if (
        existing.has(key) &&
        serverSecrets !== null &&
        serverSecrets[key] === row.value
      ) {
        continue
      }
      set[key] = row.value
    }

    const remove = project.secret_keys.filter((k) => !currentKeys.has(k))
    return { set, remove }
  }, [project.target_type, project.secret_keys, secretRows, serverSecrets])

  const configDirty = useMemo(() => {
    if (manifest !== project.manifest_yaml) return true
    if (targetId !== project.target_id) return true
    if (
      project.target_type === "kubernetes" &&
      namespace.trim() !== project.k8s_namespace
    ) {
      return true
    }
    const nextEnv = rowsToEnvRecord(envRows)
    if (JSON.stringify(nextEnv) !== JSON.stringify(project.env_vars)) return true
    if (Object.keys(secretsDiff.set).length > 0) return true
    if (secretsDiff.remove.length > 0) return true
    return false
  }, [manifest, targetId, namespace, envRows, secretsDiff, project])

  const deliveryChanged =
    currentDeployment !== undefined &&
    (targetId !== currentDeployment.target_id ||
      (project.target_type === "kubernetes" &&
        (namespace.trim() || "default") !==
          currentDeployment.snapshot_k8s_namespace))

  const isDeploying = runningDeployment !== null
  const targetReady = Boolean(selectedTarget && selectedTarget.is_online)
  const deployDisabledReason = !selectedTarget
    ? "Select a target first"
    : !selectedTarget.is_online
      ? "Target is offline"
      : undefined

  async function persistConfiguration() {
    const updated = await updateProjectConfig(project.name, {
      manifest_yaml: manifest,
      target_id: targetId ?? undefined,
      k8s_namespace:
        project.target_type === "kubernetes"
          ? namespace.trim() || "default"
          : "default",
      env_vars: rowsToEnvRecord(envRows),
      secrets_set:
        Object.keys(secretsDiff.set).length > 0 ? secretsDiff.set : undefined,
      secrets_remove:
        secretsDiff.remove.length > 0 ? secretsDiff.remove : undefined,
    })
    setEnvRows(envRecordToRows(updated.env_vars))
    setSecretRows(secretKeysToRows(updated.secret_keys))
    setServerSecrets(null)
    setPanelResetVersion((v) => v + 1)
  }

  async function saveConfiguration() {
    setBusy(true)
    setActionError(null)
    try {
      await persistConfiguration()
      setNotice("Configuration saved.")
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to save configuration.",
      )
    } finally {
      setBusy(false)
    }
  }

  function discardConfiguration() {
    setManifest(project.manifest_yaml)
    setTargetId(project.target_id)
    setNamespace(project.k8s_namespace)
    setEnvRows(envRecordToRows(project.env_vars))
    setSecretRows(secretKeysToRows(project.secret_keys))
    setServerSecrets(null)
    setPanelResetVersion((v) => v + 1)
  }

  async function handleRevealSecrets(): Promise<Record<string, string>> {
    if (serverSecrets !== null) return serverSecrets
    const loaded = await getProjectSecretsApi(project.name)
    setServerSecrets(loaded)
    return loaded
  }

  async function handleDeploy() {
    setBusy(true)
    setActionError(null)
    setNotice(null)
    try {
      if (configDirty) {
        await persistConfiguration()
      }
      const created = await triggerRelease(project.name)
      setWatchedDeployId(created.id)
      setLastAutoOpenedDeployId(created.id)
      setHistoryOpen(true)
      setEditing(false)
      setPeekTerminalOpen(false)
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to start deployment.",
      )
    } finally {
      setBusy(false)
    }
  }

  async function handleRuntimeAction(
    action: "start" | "restart" | "stop" | "down",
  ) {
    setBusy(true)
    setActionError(null)
    try {
      await runRuntimeAction(project.name, action)
      if (action === "start") {
        setNotice("Started containers.")
      } else if (action === "restart") {
        setNotice("Restarted workloads in place.")
      } else if (action === "stop") {
        setNotice("Stopped workloads. Volumes and configuration preserved.")
      } else {
        setDownConfirmOpen(false)
        setNotice("Removed containers and networks. Project is now inactive.")
      }
      void refreshRuntime()
    } catch (err) {
      setDownConfirmOpen(false)
      setActionError(
        err instanceof Error ? err.message : `Failed to ${action} project.`,
      )
    } finally {
      setBusy(false)
    }
  }

  async function handleCancelDeployment(deployId: number) {
    setActionError(null)
    try {
      await cancelRelease(deployId)
      setNotice("Cancellation requested.")
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to cancel deployment.",
      )
    }
  }

  function handleLoadSnapshot(entry: Release) {
    setManifest(entry.snapshot_manifest)
    setEnvRows(envRecordToRows(entry.snapshot_env_vars))
    setPanelResetVersion((v) => v + 1)
    setHistoryOpen(false)
    setEditing(true)
    setNotice("Restored configuration snapshot into the editor.")
  }

  async function handleSaveDetails(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setBusy(true)
    setActionError(null)
    try {
      await updateProjectConfig(project.name, {
        display_name: displayName.trim() || project.name,
        description: description.trim(),
      })
      setSettingsOpen(false)
      setNotice("Project details updated.")
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to update project details.",
      )
    } finally {
      setBusy(false)
    }
  }

  async function handleDeleteProject() {
    setBusy(true)
    setActionError(null)
    try {
      await deleteProject(project.name)
      setSettingsOpen(false)
      await navigate("/projects", { replace: true })
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to delete project.",
      )
      setBusy(false)
    }
  }

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden">
      {/* Compact Single-Row Header — fixed min-height and uniform 28px controls prevent layout jitter on project switch */}
      <header className="flex min-h-13 shrink-0 items-center border-b border-border bg-background px-5 py-2">
        <div className="flex w-full flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 flex-wrap items-center gap-2.5">
            <Link
              to="/projects"
              aria-label="Back to projects"
              className="inline-flex items-center text-muted-foreground hover:text-foreground lg:hidden"
            >
              <ArrowLeft className="size-4" />
            </Link>
            <h1 className="truncate text-base font-semibold tracking-tight">
              {project.display_name || project.name}
            </h1>
            <ProjectStateBadge state={project.state} />

            {editing ? (
              <div className="flex items-center gap-1.5">
                {compatibleTargets.length === 0 ? (
                  <Link
                    to="/targets"
                    className="rounded-md border border-dashed border-border px-2 py-1 text-xs text-muted-foreground hover:text-foreground"
                  >
                    + Add target
                  </Link>
                ) : (
                  <TargetSelect
                    id="workspace-target"
                    size="sm"
                    targets={compatibleTargets}
                    value={targetId}
                    onChange={setTargetId}
                    className="min-w-[130px] text-xs"
                  />
                )}

                {project.target_type === "kubernetes" ? (
                  <Input
                    id="workspace-namespace"
                    aria-label="Kubernetes namespace"
                    value={namespace}
                    onChange={(e) => setNamespace(e.target.value)}
                    placeholder="default"
                    className="h-7 w-28 bg-background font-mono text-xs"
                  />
                ) : null}
              </div>
            ) : selectedTarget ? (
              <span className="hidden font-mono text-xs text-muted-foreground sm:inline">
                {selectedTarget.name}
                {project.target_type === "kubernetes"
                  ? `/${namespace.trim() || "default"}`
                  : ""}
              </span>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            {isDeploying ? (
              <>
                <Button
                  type="button"
                  size="sm"
                  onClick={() => setHistoryOpen(true)}
                  title="View live deployment progress"
                >
                  <LoaderCircle className="size-3.5 animate-spin" />
                  Deploying…
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => handleCancelDeployment(runningDeployment.id)}
                >
                  <Ban className="size-3.5" />
                  Cancel
                </Button>
              </>
            ) : editing ? (
              <>
                {configDirty ? (
                  <>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={busy}
                      onClick={discardConfiguration}
                    >
                      <RotateCcw className="size-3.5" />
                      Discard
                    </Button>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={busy}
                      onClick={saveConfiguration}
                    >
                      <Save className="size-3.5" />
                      Save
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      disabled={busy || !targetReady}
                      title={deployDisabledReason}
                      onClick={handleDeploy}
                    >
                      <Rocket className="size-3.5" />
                      Save &amp; Deploy
                    </Button>
                  </>
                ) : (
                  <>
                    {project.state !== "inactive" ? (
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => {
                          setEditing(false)
                          setPeekTerminalOpen(false)
                        }}
                      >
                        <X className="size-3.5" />
                        Close editor
                      </Button>
                    ) : null}
                    <Button
                      type="button"
                      size="sm"
                      disabled={busy || !targetReady}
                      title={deployDisabledReason}
                      onClick={handleDeploy}
                    >
                      {project.state === "inactive" ? (
                        <>
                          <Rocket className="size-3.5" />
                          Deploy
                        </>
                      ) : (
                        <>
                          <CloudDownload className="size-3.5" />
                          Update
                        </>
                      )}
                    </Button>
                  </>
                )}
              </>
            ) : (
              <>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setEditing(true)}
                >
                  <Pencil className="size-3.5" />
                  Edit
                </Button>

                {project.state === "inactive" ? (
                  <Button
                    type="button"
                    size="sm"
                    disabled={busy || !targetReady}
                    title={deployDisabledReason}
                    onClick={handleDeploy}
                  >
                    <Rocket className="size-3.5" />
                    Deploy
                  </Button>
                ) : project.state === "stopped" ? (
                  <>
                    <Button
                      type="button"
                      size="sm"
                      disabled={busy || !targetReady}
                      title={deployDisabledReason}
                      onClick={() =>
                        project.target_type === "docker_compose"
                          ? handleRuntimeAction("start")
                          : handleDeploy()
                      }
                    >
                      <Play className="size-3.5" />
                      Start
                    </Button>
                    <div className="inline-flex h-7 items-center divide-x divide-border overflow-hidden rounded-[min(var(--radius-md),12px)] border border-border bg-background shadow-2xs">
                      <button
                        type="button"
                        disabled={busy || !targetReady}
                        title={deployDisabledReason}
                        onClick={handleDeploy}
                        className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-[0.8rem] font-medium text-foreground transition-colors hover:bg-muted disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <CloudDownload className="size-3.5 text-muted-foreground" />
                        Update
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => setDownConfirmOpen(true)}
                        className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-[0.8rem] font-medium text-destructive transition-colors hover:bg-destructive/10 disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <Trash2 className="size-3.5" />
                        Down
                      </button>
                    </div>
                  </>
                ) : (
                  <>
                    <Button
                      type="button"
                      size="sm"
                      disabled={busy || !targetReady}
                      title={deployDisabledReason}
                      onClick={handleDeploy}
                    >
                      <CloudDownload className="size-3.5" />
                      Update
                    </Button>
                    <div className="inline-flex h-7 items-center divide-x divide-border overflow-hidden rounded-[min(var(--radius-md),12px)] border border-border bg-background shadow-2xs">
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => handleRuntimeAction("restart")}
                        className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-[0.8rem] font-medium text-foreground transition-colors hover:bg-muted disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <RefreshCw className="size-3.5 text-muted-foreground" />
                        Restart
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => handleRuntimeAction("stop")}
                        className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-[0.8rem] font-medium text-foreground transition-colors hover:bg-muted disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <Square className="size-3 text-muted-foreground" />
                        Stop
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => setDownConfirmOpen(true)}
                        className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-[0.8rem] font-medium text-destructive transition-colors hover:bg-destructive/10 disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <Trash2 className="size-3.5" />
                        Down
                      </button>
                    </div>
                  </>
                )}
              </>
            )}

            <span
              aria-hidden="true"
              className="mx-0.5 hidden h-4 w-px bg-border sm:inline-block"
            />

            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => setHistoryOpen(true)}
              title="Deployment progress, history & rollback"
              className="text-muted-foreground hover:text-foreground sm:min-w-[6.75rem] sm:justify-start"
            >
              <span className="relative inline-flex shrink-0">
                {isDeploying ? (
                  <LoaderCircle className="size-3.5 animate-spin text-teal-600 dark:text-teal-400" />
                ) : (
                  <Clock className="size-3.5" />
                )}
                {!isDeploying && latestDeployment?.status === "failed" ? (
                  <span
                    aria-label="Latest deployment failed"
                    className="absolute -top-0.5 -right-0.5 size-1.5 rounded-full bg-destructive ring-2 ring-background"
                  />
                ) : null}
              </span>
              <span className="hidden sm:inline">History</span>
              <span className="font-mono text-xs tabular-nums">
                {history.length > 0 ? history.length : ""}
              </span>
            </Button>

            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Project settings"
              title="Project settings"
              onClick={() => setSettingsOpen(true)}
              className="text-muted-foreground hover:text-foreground"
            >
              <Settings className="size-4" />
            </Button>
          </div>
        </div>
      </header>

      {/* Banners (target-switch hint / errors / notices) */}
      {deliveryChanged ? (
        <div className="flex shrink-0 items-center gap-2 border-b border-border bg-muted/40 px-5 py-1.5 text-xs text-muted-foreground">
          <Info className="size-3.5 shrink-0" />
          <span>
            Target change applies on next deploy. Running workloads on{" "}
            <span className="font-mono text-foreground">
              {currentDeployment.target_name}
              {project.target_type === "kubernetes"
                ? `/${currentDeployment.snapshot_k8s_namespace}`
                : ""}
            </span>{" "}
            stay untouched.
          </span>
        </div>
      ) : null}

      {actionError ? (
        <div
          role="alert"
          className="flex shrink-0 items-center justify-between gap-3 border-b border-destructive/25 bg-destructive/10 px-5 py-2 text-xs text-destructive"
        >
          <span>{actionError}</span>
          <button
            type="button"
            onClick={() => setActionError(null)}
            className="underline underline-offset-2 opacity-80 hover:opacity-100"
          >
            Dismiss
          </button>
        </div>
      ) : null}

      {notice ? (
        <div
          role="status"
          className="flex shrink-0 items-center justify-between gap-3 border-b border-teal-600/20 bg-teal-600/10 px-5 py-2 text-xs text-teal-800 dark:text-teal-200"
        >
          <div className="flex items-center gap-2">
            <Check className="size-3.5 shrink-0" />
            <span>{notice}</span>
          </div>
          <button
            type="button"
            onClick={() => setNotice(null)}
            className="underline underline-offset-2 opacity-80 hover:opacity-100"
          >
            Dismiss
          </button>
        </div>
      ) : null}

      {/* Main Body: Spacious Full-Width Logs (default) OR Full-Width Editor (when editing) */}
      {editing ? (
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
          <div className="grid min-h-0 flex-1 overflow-y-auto lg:grid-cols-[minmax(0,1.65fr)_minmax(0,1fr)] lg:divide-x lg:divide-border lg:overflow-hidden">
            <div className="min-h-[320px] overflow-hidden lg:min-h-0">
              <ManifestEditor
                projectName={project.name}
                targetType={project.target_type}
                value={manifest}
                onChange={setManifest}
                dirty={manifest !== project.manifest_yaml}
              />
            </div>

            <div className="min-h-0 overflow-y-auto border-t border-border bg-sidebar/45 px-5 py-4 lg:border-t-0">
              <EnvSecretsPanel
                targetType={project.target_type}
                envRows={envRows}
                onEnvRowsChange={setEnvRows}
                secretRows={secretRows}
                serverSecrets={serverSecrets}
                onSecretRowsChange={setSecretRows}
                onRevealSecrets={handleRevealSecrets}
                resetVersion={panelResetVersion}
              />
            </div>
          </div>

          {/* Optional theme-aware collapsible live logs drawer while editing */}
          {project.state !== "inactive" ? (
            <div className="shrink-0 border-t border-border bg-sidebar">
              <button
                type="button"
                aria-expanded={peekTerminalOpen}
                onClick={() => setPeekTerminalOpen((v) => !v)}
                className="flex w-full cursor-pointer items-center justify-between gap-2 px-5 py-2 text-xs font-medium text-muted-foreground transition-colors hover:bg-muted/60 hover:text-foreground"
              >
                <span className="inline-flex items-center gap-2">
                  <Terminal className="size-3.5" />
                  <span>Live logs</span>
                </span>
                {peekTerminalOpen ? (
                  <ChevronDown className="size-3.5" />
                ) : (
                  <ChevronUp className="size-3.5" />
                )}
              </button>
              {peekTerminalOpen ? (
                <div className="h-64 overflow-hidden border-t border-border/70 p-3">
                  <WorkspaceTerminal
                    projectName={project.name}
                    projectState={project.state}
                    targetType={project.target_type}
                    services={runtimeServices}
                    selectedService={selectedService}
                    onSelectedServiceChange={setSelectedService}
                  />
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden bg-muted/45 p-3.5 lg:flex-row dark:bg-sidebar/60">
          <ServiceStatusStrip
            services={runtimeServices}
            loading={runtimeLoading}
            error={runtimeError}
            targetType={project.target_type}
            projectState={project.state}
            selectedService={selectedService}
            onSelectServiceLogs={setSelectedService}
            onOpenShell={(svc) => setExecTarget(svc)}
            onRefresh={() => void refreshRuntime()}
          />

          <div className="min-h-0 min-w-0 flex-1 overflow-hidden">
            <WorkspaceTerminal
              projectName={project.name}
              projectState={project.state}
              targetType={project.target_type}
              services={runtimeServices}
              selectedService={selectedService}
              onSelectedServiceChange={setSelectedService}
            />
          </div>
        </div>
      )}

      {/* Interactive Container Shell Dialog (lazy-loaded xterm.js) */}
      {execTarget ? (
        <Suspense fallback={null}>
          <ContainerTerminalDialog
            projectName={project.name}
            targetType={project.target_type}
            service={execTarget}
            onClose={() => setExecTarget(null)}
          />
        </Suspense>
      ) : null}

      {/* Deployments & History Dialog */}
      <Dialog open={historyOpen} onOpenChange={setHistoryOpen}>
        <DialogContent className="flex h-[80vh] flex-col gap-0 overflow-hidden p-0 sm:max-w-5xl">
          <div className="shrink-0 border-b border-border px-5 py-3.5 pr-12">
            <DialogTitle>Deployments &amp; history</DialogTitle>
            <DialogDescription className="mt-1">
              Track live 5-step deployment progress, inspect past logs, or
              restore an earlier snapshot into the editor.
            </DialogDescription>
          </div>
          <div className="min-h-0 flex-1 overflow-hidden">
            <ReleasesPanel
              key={latestDeployment?.id ?? "empty"}
              releases={history}
              currentReleaseId={project.current_release_id}
              targetType={project.target_type}
              initialSelectedId={latestDeployment?.id}
              onLoadSnapshot={handleLoadSnapshot}
              onCancelRelease={handleCancelDeployment}
            />
          </div>
        </DialogContent>
      </Dialog>

      {/* Settings Dialog */}
      <Dialog open={settingsOpen} onOpenChange={setSettingsOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Project settings</DialogTitle>
            <DialogDescription>
              Manage metadata or delete this project from the workspace.
            </DialogDescription>
          </DialogHeader>

          <form onSubmit={handleSaveDetails} className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="settings-display-name">Display name</Label>
              <Input
                id="settings-display-name"
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                className="h-9"
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="settings-description">Description</Label>
              <Input
                id="settings-description"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                className="h-9"
              />
            </div>
            <div className="grid grid-cols-2 gap-4 rounded-lg border border-border bg-muted/25 p-3 text-xs">
              <div>
                <div className="text-muted-foreground">Identifier</div>
                <div className="mt-0.5 font-mono text-foreground">
                  {project.name}
                </div>
              </div>
              <div>
                <div className="text-muted-foreground">Type</div>
                <div className="mt-0.5 text-foreground">
                  {formatTargetType(project.target_type)}
                </div>
              </div>
            </div>
            <div className="flex justify-end">
              <Button type="submit" size="sm" disabled={busy}>
                Save details
              </Button>
            </div>
          </form>

          <section className="space-y-2.5 border-t border-border pt-4">
            <h3 className="text-sm font-semibold text-destructive">
              Delete project
            </h3>
            <p className="text-xs leading-relaxed text-muted-foreground">
              {project.state === "inactive"
                ? "Removes this project from the workspace list while keeping deployment history archived."
                : "Run Down first to remove running containers or workloads before deleting this project."}
            </p>
            <Button
              type="button"
              variant="destructive"
              size="sm"
              disabled={busy || project.state !== "inactive"}
              onClick={handleDeleteProject}
            >
              Delete project
            </Button>
          </section>
        </DialogContent>
      </Dialog>

      {/* Down Confirmation Dialog */}
      <Dialog open={downConfirmOpen} onOpenChange={setDownConfirmOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              Take down {project.display_name || project.name}?
            </DialogTitle>
            <DialogDescription>
              {project.target_type === "docker_compose"
                ? `Runs docker compose -p ${project.name} down --remove-orphans. Containers and networks are removed; named volumes and configuration are preserved.`
                : `Removes managed Kubernetes resources labeled lane.io/project=${project.name} in namespace ${project.k8s_namespace}. PersistentVolumeClaims and configuration are preserved.`}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setDownConfirmOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              onClick={() => handleRuntimeAction("down")}
            >
              Run Down
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

export function ProjectNotFound({ name }: { name: string }) {
  return (
    <div className="flex h-full flex-col items-center justify-center px-6 text-center">
      <h1 className="text-lg font-semibold">Project not found</h1>
      <p className="mt-1 text-sm text-muted-foreground">
        No project named <span className="font-mono">{name}</span> exists in
        this workspace.
      </p>
      <div className="mt-4">
        <Link
          to="/projects"
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          Back to overview
        </Link>
      </div>
    </div>
  )
}
