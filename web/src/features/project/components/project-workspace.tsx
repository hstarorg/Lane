import { useEffect, useMemo, useRef, useState, type FormEvent } from "react"
import { Link, useNavigate } from "react-router"
import {
  ArrowLeft,
  Ban,
  Check,
  ChevronDown,
  ChevronUp,
  CircleArrowUp,
  Clock,
  Info,
  LoaderCircle,
  Play,
  RefreshCw,
  Rocket,
  RotateCcw,
  Save,
  Square,
  Trash2,
  X,
} from "lucide-react"
import { cn } from "cn"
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
import { formatTargetType, type Project, type Release } from "../types"
import {
  EnvSecretsPanel,
  type EnvRow,
  type SecretRow,
} from "./env-secrets-panel"
import { ManifestEditor } from "./manifest-editor"
import { ReleasesPanel } from "./releases-panel"
import { RuntimePanel } from "./runtime-panel"
import { ProjectStateBadge } from "./state-badge"
import { TargetSelect } from "./target-select"

type WorkspaceTab = "runtime" | "config" | "history" | "settings"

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

function DeployOutputBar({
  deployment,
  onCancel,
  onDismiss,
  onOpenRuntime,
  showRuntimeLink,
}: {
  deployment: Release
  onCancel: () => void
  onDismiss: () => void
  onOpenRuntime: () => void
  showRuntimeLink: boolean
}) {
  const isRunning =
    deployment.status === "pending" || deployment.status === "running"
  const [expanded, setExpanded] = useState(true)
  const logRef = useRef<HTMLPreElement>(null)

  const combinedLogs = useMemo(() => {
    const parts: string[] = []
    for (const step of deployment.steps) {
      if (step.log_text) {
        parts.push(step.log_text)
      }
      if (step.error_message) {
        parts.push(`[error] ${step.error_message}`)
      }
    }
    return parts.join("\n")
  }, [deployment.steps])

  useEffect(() => {
    if (!expanded || !logRef.current) return
    logRef.current.scrollTop = logRef.current.scrollHeight
  }, [combinedLogs, expanded])

  return (
    <div className="shrink-0 border-b border-zinc-800 bg-zinc-950 text-zinc-100">
      <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-2.5">
        <div className="flex min-w-0 flex-wrap items-center gap-3">
          <div className="flex items-center gap-2 text-sm font-medium">
            {isRunning ? (
              <>
                <LoaderCircle className="size-4 animate-spin text-teal-400" />
                <span>Deploying…</span>
              </>
            ) : deployment.status === "succeeded" ? (
              <>
                <Check className="size-4 text-teal-400" />
                <span className="text-teal-300">Deployed</span>
              </>
            ) : deployment.status === "canceled" ? (
              <>
                <Ban className="size-4 text-zinc-400" />
                <span className="text-zinc-300">Deployment canceled</span>
              </>
            ) : (
              <>
                <X className="size-4 text-red-400" />
                <span className="text-red-300">Deployment failed</span>
              </>
            )}
          </div>

          <div className="hidden flex-wrap items-center gap-1.5 sm:flex">
            {deployment.steps.map((step) => (
              <span
                key={step.step_order}
                className={cn(
                  "inline-flex items-center gap-1 rounded px-1.5 py-0.5 font-mono text-[11px]",
                  step.status === "succeeded" && "bg-teal-500/15 text-teal-300",
                  step.status === "running" && "bg-zinc-800 text-zinc-100",
                  step.status === "failed" && "bg-red-500/20 text-red-300",
                  (step.status === "pending" ||
                    step.status === "skipped" ||
                    step.status === "canceled") &&
                    "text-zinc-500",
                )}
              >
                {step.status === "running" ? (
                  <LoaderCircle className="size-3 animate-spin" />
                ) : step.status === "succeeded" ? (
                  <Check className="size-3" />
                ) : step.status === "failed" ? (
                  <X className="size-3" />
                ) : null}
                {step.step_key}
              </span>
            ))}
          </div>
        </div>

        <div className="flex items-center gap-1.5">
          {deployment.status === "succeeded" && showRuntimeLink ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={onOpenRuntime}
              className="h-7 text-xs text-teal-300 hover:bg-zinc-800 hover:text-teal-200"
            >
              View logs
            </Button>
          ) : null}
          {isRunning ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={onCancel}
              className="h-7 text-xs text-red-300 hover:bg-red-500/15 hover:text-red-200"
            >
              <Ban className="size-3.5" />
              Cancel
            </Button>
          ) : null}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setExpanded((v) => !v)}
            className="h-7 text-xs text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
          >
            {expanded ? (
              <>
                <ChevronUp className="size-3.5" />
                Hide output
              </>
            ) : (
              <>
                <ChevronDown className="size-3.5" />
                Show output
              </>
            )}
          </Button>
          {!isRunning ? (
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Dismiss deployment output"
              onClick={onDismiss}
              className="size-7 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
            >
              <X className="size-3.5" />
            </Button>
          ) : null}
        </div>
      </div>

      {expanded ? (
        <pre
          ref={logRef}
          className="max-h-44 overflow-auto border-t border-zinc-800/80 px-5 py-3 font-mono text-xs leading-5 text-zinc-200 whitespace-pre-wrap break-words"
        >
          {combinedLogs ||
            deployment.error_message ||
            (isRunning ? "Starting deployment..." : "No output.")}
        </pre>
      ) : null}
    </div>
  )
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

  const [tab, setTab] = useState<WorkspaceTab>(() =>
    project.state === "inactive" ? "config" : "runtime",
  )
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
  const [watchedDeployId, setWatchedDeployId] = useState<number | null>(null)
  const [selectedHistoryId, setSelectedHistoryId] = useState<
    number | undefined
  >(undefined)

  const selectedTarget = compatibleTargets.find((t) => t.id === targetId)

  const runningDeployment = useMemo(
    () =>
      history.find((r) => r.status === "pending" || r.status === "running") ??
      null,
    [history],
  )

  const watchedDeployment = useMemo(() => {
    if (runningDeployment) return runningDeployment
    if (watchedDeployId === null) return null
    return history.find((r) => r.id === watchedDeployId) ?? null
  }, [history, runningDeployment, watchedDeployId])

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
  }, [
    manifest,
    targetId,
    namespace,
    envRows,
    secretsDiff,
    project,
  ])

  const deliveryChanged =
    currentDeployment !== undefined &&
    (targetId !== currentDeployment.target_id ||
      (project.target_type === "kubernetes" &&
        (namespace.trim() || "default") !==
          currentDeployment.snapshot_k8s_namespace))

  const isDeploying = runningDeployment !== null
  const targetReady = Boolean(selectedTarget && selectedTarget.is_online)
  const deployDisabledReason = !selectedTarget
    ? "Select a target in Configuration first"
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
      setSelectedHistoryId(created.id)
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
    setTab("config")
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
      {/* Unified Compact Header + Tabs */}
      <div className="shrink-0 border-b border-border bg-background px-6 pt-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 items-center gap-2.5">
            <Link
              to="/projects"
              aria-label="Back to projects"
              className="inline-flex items-center text-muted-foreground hover:text-foreground lg:hidden"
            >
              <ArrowLeft className="size-4" />
            </Link>
            <h1 className="truncate text-lg font-semibold tracking-tight">
              {project.display_name || project.name}
            </h1>
            <ProjectStateBadge state={project.state} />
            {selectedTarget ? (
              <span className="hidden font-mono text-xs text-muted-foreground sm:inline">
                {selectedTarget.name}
                {project.target_type === "kubernetes"
                  ? `/${namespace.trim() || "default"}`
                  : ""}
              </span>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {isDeploying ? (
              <>
                <Button type="button" size="sm" disabled>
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
            ) : configDirty ? (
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
            ) : project.state === "inactive" ? (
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
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={busy || !targetReady}
                  title={deployDisabledReason}
                  onClick={handleDeploy}
                >
                  <CircleArrowUp className="size-3.5" />
                  Update
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={busy}
                  onClick={() => setDownConfirmOpen(true)}
                  className="text-destructive hover:text-destructive"
                >
                  <Trash2 className="size-3.5" />
                  Down
                </Button>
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
                  <CircleArrowUp className="size-3.5" />
                  Update
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={busy}
                  onClick={() => handleRuntimeAction("restart")}
                >
                  <RefreshCw className="size-3.5" />
                  Restart
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={busy}
                  onClick={() => handleRuntimeAction("stop")}
                >
                  <Square className="size-3.5" />
                  Stop
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={busy}
                  onClick={() => setDownConfirmOpen(true)}
                  className="text-destructive hover:text-destructive"
                >
                  <Trash2 className="size-3.5" />
                  Down
                </Button>
              </>
            )}
          </div>
        </div>

        <div role="tablist" className="mt-3 -mb-px flex items-center gap-6">
          {(
            [
              { id: "runtime", label: "Runtime" },
              { id: "config", label: "Configuration" },
              { id: "settings", label: "Settings" },
            ] as const
          ).map((item) => {
            const active = tab === item.id
            return (
              <button
                key={item.id}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setTab(item.id)}
                className={cn(
                  "inline-flex items-center gap-1.5 border-b-2 pb-2.5 text-sm font-medium transition-colors",
                  active
                    ? "border-foreground text-foreground"
                    : "border-transparent text-muted-foreground hover:text-foreground",
                )}
              >
                {item.label}
                {item.id === "config" && configDirty ? (
                  <span
                    aria-label="Unsaved changes"
                    className="size-1.5 rounded-full bg-amber-500"
                  />
                ) : null}
              </button>
            )
          })}

          <button
            type="button"
            role="tab"
            aria-selected={tab === "history"}
            onClick={() => setTab("history")}
            className={cn(
              "ml-auto inline-flex items-center gap-1.5 border-b-2 pb-2.5 text-sm font-medium transition-colors",
              tab === "history"
                ? "border-foreground text-foreground"
                : "border-transparent text-muted-foreground hover:text-foreground",
            )}
          >
            <Clock className="size-3.5" />
            History
            {history.length > 0 ? (
              <span className="font-mono text-xs text-muted-foreground">
                ({history.length})
              </span>
            ) : null}
          </button>
        </div>
      </div>

      {watchedDeployment && tab !== "history" ? (
        <DeployOutputBar
          deployment={watchedDeployment}
          onCancel={() => handleCancelDeployment(watchedDeployment.id)}
          onDismiss={() => setWatchedDeployId(null)}
          onOpenRuntime={() => setTab("runtime")}
          showRuntimeLink={tab !== "runtime"}
        />
      ) : null}

      {actionError ? (
        <div
          role="alert"
          className="flex shrink-0 items-center justify-between gap-3 border-b border-destructive/25 bg-destructive/10 px-6 py-2 text-sm text-destructive"
        >
          <span>{actionError}</span>
          <button
            type="button"
            onClick={() => setActionError(null)}
            className="text-xs underline underline-offset-2 opacity-80 hover:opacity-100"
          >
            Dismiss
          </button>
        </div>
      ) : null}

      {notice ? (
        <div
          role="status"
          className="flex shrink-0 items-center justify-between gap-3 border-b border-teal-600/20 bg-teal-600/10 px-6 py-2 text-sm text-teal-800 dark:text-teal-200"
        >
          <div className="flex items-center gap-2">
            <Check className="size-4 shrink-0" />
            <span>{notice}</span>
          </div>
          <button
            type="button"
            onClick={() => setNotice(null)}
            className="text-xs underline underline-offset-2 opacity-80 hover:opacity-100"
          >
            Dismiss
          </button>
        </div>
      ) : null}

      {/* Full-Height Workspace Body */}
      <div className="min-h-0 flex-1 overflow-hidden">
        {tab === "runtime" ? (
          <RuntimePanel
            projectName={project.name}
            projectState={project.state}
            targetType={project.target_type}
          />
        ) : null}

        {tab === "config" ? (
          <div className="flex h-full min-h-0 flex-col overflow-hidden">
            <div className="grid min-h-0 flex-1 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)] lg:divide-x lg:divide-border">
              <div className="min-h-0 overflow-hidden">
                <ManifestEditor
                  projectName={project.name}
                  targetType={project.target_type}
                  value={manifest}
                  onChange={setManifest}
                  dirty={manifest !== project.manifest_yaml}
                />
              </div>

              <div className="min-h-0 overflow-y-auto px-5 py-5">
                <section className="space-y-3 pb-5">
                  <div className="flex items-center justify-between">
                    <h2 className="text-sm font-medium text-foreground">
                      Target
                    </h2>
                    <span className="text-xs text-muted-foreground">
                      {formatTargetType(project.target_type)}
                    </span>
                  </div>

                  <div className="space-y-3">
                    <div className="space-y-1.5">
                      <Label
                        htmlFor="workspace-target"
                        className="text-xs text-muted-foreground"
                      >
                        Host / cluster
                      </Label>
                      {compatibleTargets.length === 0 ? (
                        <p className="rounded-lg border border-dashed border-border px-3 py-2 text-xs text-muted-foreground">
                          No matching target yet.{" "}
                          <Link
                            to="/targets"
                            className="font-medium text-foreground underline underline-offset-2"
                          >
                            Add a target
                          </Link>{" "}
                          to deploy this project.
                        </p>
                      ) : (
                        <TargetSelect
                          id="workspace-target"
                          targets={compatibleTargets}
                          value={targetId}
                          onChange={setTargetId}
                          className="h-9 w-full"
                        />
                      )}
                    </div>

                    {project.target_type === "kubernetes" ? (
                      <div className="space-y-1.5">
                        <Label
                          htmlFor="workspace-namespace"
                          className="text-xs text-muted-foreground"
                        >
                          Namespace
                        </Label>
                        <Input
                          id="workspace-namespace"
                          value={namespace}
                          onChange={(e) => setNamespace(e.target.value)}
                          placeholder="default"
                          className="h-9 bg-background font-mono text-sm"
                        />
                      </div>
                    ) : null}

                    {deliveryChanged ? (
                      <p className="flex items-start gap-1.5 text-xs leading-relaxed text-muted-foreground">
                        <Info className="mt-0.5 size-3.5 shrink-0" />
                        <span>
                          Applies on next deploy. Running workloads on{" "}
                          <span className="font-mono text-foreground">
                            {currentDeployment.target_name}
                            {project.target_type === "kubernetes"
                              ? `/${currentDeployment.snapshot_k8s_namespace}`
                              : ""}
                          </span>{" "}
                          stay untouched.
                        </span>
                      </p>
                    ) : null}
                  </div>
                </section>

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
          </div>
        ) : null}

        {tab === "history" ? (
          <ReleasesPanel
            releases={history}
            currentReleaseId={project.current_release_id}
            targetType={project.target_type}
            initialSelectedId={selectedHistoryId}
            onLoadSnapshot={handleLoadSnapshot}
            onCancelRelease={handleCancelDeployment}
          />
        ) : null}

        {tab === "settings" ? (
          <div className="h-full overflow-y-auto px-8 py-6">
            <div className="max-w-lg space-y-8">
              <form onSubmit={handleSaveDetails} className="space-y-4">
                <h2 className="text-base font-semibold">Project details</h2>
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
                <div className="grid grid-cols-2 gap-4 pt-1 text-sm">
                  <div>
                    <div className="text-xs text-muted-foreground">
                      Project identifier
                    </div>
                    <div className="mt-0.5 font-mono text-foreground">
                      {project.name}
                    </div>
                  </div>
                  <div>
                    <div className="text-xs text-muted-foreground">
                      Orchestration type
                    </div>
                    <div className="mt-0.5 text-foreground">
                      {formatTargetType(project.target_type)}
                    </div>
                  </div>
                </div>
                <div>
                  <Button type="submit" size="sm">
                    Save details
                  </Button>
                </div>
              </form>

              <section className="space-y-3 border-t border-border pt-6">
                <h2 className="text-base font-semibold text-destructive">
                  Delete project
                </h2>
                <p className="text-sm leading-relaxed text-muted-foreground">
                  {project.state === "inactive"
                    ? "Removes this project from the workspace list while keeping deployment history archived."
                    : "Run Down first to remove running containers or workloads before deleting this project."}
                </p>
                <Button
                  type="button"
                  variant="destructive"
                  size="sm"
                  disabled={project.state !== "inactive"}
                  onClick={handleDeleteProject}
                >
                  Delete project
                </Button>
              </section>
            </div>
          </div>
        ) : null}
      </div>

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
