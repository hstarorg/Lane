import { useEffect, useMemo, useState, type FormEvent } from "react"
import { Link, useNavigate } from "react-router"
import {
  ArrowLeft,
  Check,
  Info,
  MoreHorizontal,
  Play,
  RefreshCw,
  Rocket,
  RotateCcw,
  Save,
  Square,
  Trash2,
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
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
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
import { ReleaseDialog } from "./release-dialog"
import { ReleasesPanel } from "./releases-panel"
import { RuntimePanel } from "./runtime-panel"
import { ProjectStateBadge } from "./state-badge"
import { TargetSelect } from "./target-select"

type WorkspaceTab = "runtime" | "config" | "releases" | "settings"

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
  const releases = getProjectReleases(project.id)
  const currentRelease = getCurrentRelease(project)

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
  const [releaseOpen, setReleaseOpen] = useState(false)
  const [downConfirmOpen, setDownConfirmOpen] = useState(false)
  const [selectedReleaseId, setSelectedReleaseId] = useState<number | undefined>(
    undefined,
  )

  const selectedTarget = compatibleTargets.find((t) => t.id === targetId)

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
    currentRelease !== undefined &&
    (targetId !== currentRelease.target_id ||
      (project.target_type === "kubernetes" &&
        (namespace.trim() || "default") !==
          currentRelease.snapshot_k8s_namespace))

  const nextSeq = (releases[0]?.seq ?? 0) + 1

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

  async function handleConfirmRelease(input: {
    version: string
    note: string
  }) {
    if (configDirty) return
    setBusy(true)
    setActionError(null)
    try {
      const created = await triggerRelease(project.name, input)
      setSelectedReleaseId(created.id)
      setTab("releases")
      setNotice(`Release #${created.seq} (${created.version}) started.`)
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to start release.",
      )
    } finally {
      setBusy(false)
    }
  }

  async function handleRuntimeAction(action: "restart" | "stop" | "down") {
    setBusy(true)
    setActionError(null)
    try {
      await runRuntimeAction(project.name, action)
      if (action === "restart") {
        setNotice("Restarted running workloads in place.")
      } else if (action === "stop") {
        setNotice("Stopped workloads. Release history and volumes preserved.")
      } else {
        setDownConfirmOpen(false)
        setNotice("Released runtime resources. Project is now inactive.")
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

  async function handleCancelRelease(releaseId: number) {
    setActionError(null)
    try {
      await cancelRelease(releaseId)
      setNotice("Cancellation requested.")
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to cancel release.",
      )
    }
  }

  function handleLoadSnapshot(release: Release) {
    setManifest(release.snapshot_manifest)
    setEnvRows(envRecordToRows(release.snapshot_env_vars))
    setPanelResetVersion((v) => v + 1)
    setTab("config")
    setNotice(`Loaded manifest from release #${release.seq} into the editor.`)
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

  const releaseLabel =
    project.state === "inactive"
      ? "Deploy"
      : project.state === "stopped"
        ? "Start"
        : "Release"

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden">
      {/* Unified Compact Header + Tabs (1 divider line total) */}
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
            {currentRelease ? (
              <span className="hidden font-mono text-xs text-muted-foreground sm:inline">
                #{currentRelease.seq} · {currentRelease.version}
              </span>
            ) : null}
          </div>

          <div className="flex items-center gap-2">
            <Button
              type="button"
              size="default"
              disabled={configDirty || busy || project.target_id === null}
              title={
                configDirty
                  ? "Save or cancel unsaved changes first"
                  : project.target_id === null
                    ? "Select a delivery target in Configuration first"
                    : undefined
              }
              onClick={() => setReleaseOpen(true)}
            >
              {project.state === "stopped" ? (
                <Play className="size-3.5" />
              ) : (
                <Rocket className="size-3.5" />
              )}
              {releaseLabel}
            </Button>

            {project.state !== "inactive" ? (
              <DropdownMenu>
                <DropdownMenuTrigger
                  render={
                    <Button
                      type="button"
                      variant="outline"
                      size="icon"
                      disabled={configDirty || busy}
                      title={
                        configDirty
                          ? "Save or cancel unsaved changes first"
                          : "Runtime actions"
                      }
                      aria-label="Runtime actions"
                    />
                  }
                >
                  <MoreHorizontal className="size-4" />
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="w-44">
                  {project.state === "running" ? (
                    <>
                      <DropdownMenuItem
                        onClick={() => handleRuntimeAction("restart")}
                      >
                        <RefreshCw className="size-4" />
                        Restart
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        onClick={() => handleRuntimeAction("stop")}
                      >
                        <Square className="size-4" />
                        Stop
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                    </>
                  ) : null}
                  <DropdownMenuItem
                    variant="destructive"
                    onClick={() => setDownConfirmOpen(true)}
                  >
                    <Trash2 className="size-4" />
                    Down (release)
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            ) : null}
          </div>
        </div>

        <div
          role="tablist"
          className="mt-3 -mb-px flex items-center gap-6"
        >
          {(
            [
              { id: "runtime", label: "Runtime" },
              { id: "config", label: "Configuration" },
              { id: "releases", label: `Releases (${releases.length})` },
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
        </div>
      </div>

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
            {configDirty ? (
              <div className="flex shrink-0 items-center justify-between gap-3 border-b border-amber-500/25 bg-amber-500/10 px-6 py-2">
                <span className="text-sm text-amber-800 dark:text-amber-200">
                  Unsaved configuration changes — save or cancel before deploying
                </span>
                <div className="flex items-center gap-2">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={busy}
                    onClick={discardConfiguration}
                  >
                    <RotateCcw className="size-3.5" />
                    Cancel
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    disabled={busy}
                    onClick={saveConfiguration}
                  >
                    <Save className="size-3.5" />
                    {busy ? "Saving..." : "Save"}
                  </Button>
                </div>
              </div>
            ) : null}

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
                      Delivery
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
                        Target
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
                          Applies on next release. Running workloads on{" "}
                          <span className="font-mono text-foreground">
                            {currentRelease.target_name}
                            {project.target_type === "kubernetes"
                              ? `/${currentRelease.snapshot_k8s_namespace}`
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

        {tab === "releases" ? (
          <ReleasesPanel
            releases={releases}
            currentReleaseId={project.current_release_id}
            targetType={project.target_type}
            initialSelectedId={selectedReleaseId}
            onLoadSnapshot={handleLoadSnapshot}
            onCancelRelease={handleCancelRelease}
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
                    ? "Removes this project from the workspace list while keeping historical release records archived."
                    : "Run Down first to release runtime resources before deleting this project."}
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

      <ReleaseDialog
        open={releaseOpen}
        onOpenChange={setReleaseOpen}
        project={project}
        target={selectedTarget}
        nextSeq={nextSeq}
        onConfirm={handleConfirmRelease}
      />

      <Dialog open={downConfirmOpen} onOpenChange={setDownConfirmOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              Release runtime resources for {project.name}?
            </DialogTitle>
            <DialogDescription>
              {project.target_type === "docker_compose"
                ? `Runs docker compose -p ${project.name} down --remove-orphans. Containers and networks are removed; named volumes and Lane project configuration are preserved.`
                : `Removes managed Kubernetes resources labeled lane.io/project=${project.name} in namespace ${project.k8s_namespace}. PersistentVolumeClaims and Lane project configuration are preserved.`}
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
