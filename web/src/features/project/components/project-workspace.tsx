import { useMemo, useState, type FormEvent } from "react"
import { Link, useNavigate } from "react-router"
import {
  ArrowLeft,
  Boxes,
  Check,
  Container,
  Info,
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
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { formatRelativeTime } from "../format"
import { useProjectStore } from "../store-context"
import { formatTargetType, type Project, type Release } from "../types"
import { EnvSecretsPanel, type EnvRow } from "./env-secrets-panel"
import { ManifestEditor } from "./manifest-editor"
import { ReleaseDialog } from "./release-dialog"
import { ReleasesPanel } from "./releases-panel"
import { ProjectStateBadge } from "./state-badge"
import { TargetSelect } from "./target-select"

type WorkspaceTab = "config" | "releases" | "settings"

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

export function ProjectWorkspace({ project }: { project: Project }) {
  const navigate = useNavigate()
  const {
    targets,
    getProjectReleases,
    getCurrentRelease,
    updateProjectConfig,
    triggerRelease,
    runRuntimeAction,
    deleteProject,
  } = useProjectStore()

  const compatibleTargets = useMemo(
    () => targets.filter((t) => t.target_type === project.target_type),
    [targets, project.target_type],
  )
  const releases = getProjectReleases(project.id)
  const currentRelease = getCurrentRelease(project)

  const [tab, setTab] = useState<WorkspaceTab>("config")
  const [manifest, setManifest] = useState(project.manifest_yaml)
  const [envRows, setEnvRows] = useState<EnvRow[]>(() =>
    envRecordToRows(project.env_vars),
  )
  const [secretKeys, setSecretKeys] = useState<string[]>(project.secret_keys)
  const [targetId, setTargetId] = useState<number>(project.target_id)
  const [namespace, setNamespace] = useState<string>(project.k8s_namespace)

  const [displayName, setDisplayName] = useState(project.display_name)
  const [description, setDescription] = useState(project.description)

  const [notice, setNotice] = useState<string | null>(null)
  const [releaseOpen, setReleaseOpen] = useState(false)
  const [downConfirmOpen, setDownConfirmOpen] = useState(false)
  const [selectedReleaseId, setSelectedReleaseId] = useState<number | undefined>(
    undefined,
  )

  const selectedTarget = compatibleTargets.find((t) => t.id === targetId)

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
    if (JSON.stringify(secretKeys) !== JSON.stringify(project.secret_keys)) {
      return true
    }
    return false
  }, [manifest, targetId, namespace, envRows, secretKeys, project])

  const deliveryChanged =
    currentRelease !== undefined &&
    (targetId !== currentRelease.target_id ||
      (project.target_type === "kubernetes" &&
        (namespace.trim() || "default") !==
          currentRelease.snapshot_k8s_namespace))

  const nextSeq = (releases[0]?.seq ?? 0) + 1
  const RuntimeIcon =
    project.target_type === "docker_compose" ? Container : Boxes

  function saveConfiguration() {
    updateProjectConfig(project.id, {
      manifest_yaml: manifest,
      target_id: targetId,
      k8s_namespace:
        project.target_type === "kubernetes"
          ? namespace.trim() || "default"
          : "default",
      env_vars: rowsToEnvRecord(envRows),
      secret_keys: secretKeys,
    })
    setNotice("Workspace configuration saved.")
  }

  function discardConfiguration() {
    setManifest(project.manifest_yaml)
    setTargetId(project.target_id)
    setNamespace(project.k8s_namespace)
    setEnvRows(envRecordToRows(project.env_vars))
    setSecretKeys(project.secret_keys)
  }

  function handleAddSecret(key: string) {
    setSecretKeys((prev) => (prev.includes(key) ? prev : [...prev, key]))
  }

  function handleRemoveSecret(key: string) {
    setSecretKeys((prev) => prev.filter((k) => k !== key))
  }

  function handleConfirmRelease(input: { version: string; note: string }) {
    if (configDirty) {
      updateProjectConfig(project.id, {
        manifest_yaml: manifest,
        target_id: targetId,
        k8s_namespace:
          project.target_type === "kubernetes"
            ? namespace.trim() || "default"
            : "default",
        env_vars: rowsToEnvRecord(envRows),
        secret_keys: secretKeys,
      })
    }
    const created = triggerRelease(project.id, input)
    setSelectedReleaseId(created.id)
    setTab("releases")
    setNotice(`Release #${created.seq} (${created.version}) succeeded.`)
  }

  function handleRuntimeAction(action: "restart" | "stop" | "down") {
    runRuntimeAction(project.id, action)
    if (action === "restart") {
      setNotice(
        "Restarted running workloads in place (no new release created).",
      )
    } else if (action === "stop") {
      setNotice("Stopped workloads. Release history and volumes preserved.")
    } else {
      setDownConfirmOpen(false)
      setNotice(
        "Released runtime resources (volumes/PVCs preserved). Project is now inactive.",
      )
    }
  }

  function handleLoadSnapshot(release: Release) {
    setManifest(release.snapshot_manifest)
    setEnvRows(envRecordToRows(release.snapshot_env_vars))
    setTab("config")
    setNotice(
      `Loaded manifest and environment variables from release #${release.seq} into the editor.`,
    )
  }

  function handleSaveDetails(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    updateProjectConfig(project.id, {
      display_name: displayName.trim() || project.name,
      description: description.trim(),
    })
    setNotice("Project details updated.")
  }

  async function handleDeleteProject() {
    deleteProject(project.id)
    await navigate("/projects", { replace: true })
  }

  const releaseLabel =
    project.state === "inactive"
      ? "Deploy"
      : project.state === "stopped"
        ? "Start"
        : "Release update"

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden">
      {/* Row 1: Dockge-style compact action header */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-border bg-background px-5 py-3">
        <div className="flex min-w-0 items-center gap-3">
          <Link
            to="/projects"
            aria-label="Back to projects"
            className="inline-flex items-center text-muted-foreground hover:text-foreground lg:hidden"
          >
            <ArrowLeft className="size-4" />
          </Link>

          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="truncate text-base font-semibold tracking-tight">
                {project.display_name || project.name}
              </h1>
              <span className="rounded border border-border bg-muted/40 px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
                {project.name}
              </span>
              <ProjectStateBadge state={project.state} />
            </div>
            <div className="mt-0.5 flex flex-wrap items-center gap-x-3 text-xs text-muted-foreground">
              <span>
                Active:{" "}
                <span className="font-mono text-foreground">
                  {currentRelease
                    ? `#${currentRelease.seq} (${currentRelease.version})`
                    : "None"}
                </span>
              </span>
              <span>Updated {formatRelativeTime(project.updated_at)}</span>
            </div>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <Button
            type="button"
            size="sm"
            onClick={() => setReleaseOpen(true)}
          >
            {project.state === "stopped" ? (
              <Play className="size-3.5" />
            ) : (
              <Rocket className="size-3.5" />
            )}
            {releaseLabel}
          </Button>

          {project.state === "running" ? (
            <>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => handleRuntimeAction("restart")}
              >
                <RefreshCw className="size-3.5" />
                Restart
              </Button>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => handleRuntimeAction("stop")}
              >
                <Square className="size-3.5" />
                Stop
              </Button>
            </>
          ) : null}

          {project.state !== "inactive" ? (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setDownConfirmOpen(true)}
            >
              <Trash2 className="size-3.5" />
              Down
            </Button>
          ) : null}
        </div>
      </div>

      {/* Row 2: Workspace Tabs */}
      <div className="flex shrink-0 items-center justify-between gap-3 border-b border-border bg-background px-5">
        <div role="tablist" className="-mb-px flex items-center gap-5">
          {(
            [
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
                  "border-b-2 py-2.5 text-xs font-medium transition-colors",
                  active
                    ? "border-foreground text-foreground"
                    : "border-transparent text-muted-foreground hover:text-foreground",
                )}
              >
                {item.label}
              </button>
            )
          })}
        </div>

        <div className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
          <RuntimeIcon className="size-3.5" />
          <span>{formatTargetType(project.target_type)}</span>
        </div>
      </div>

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

      {/* Row 3: Full-Height Stage */}
      <div className="min-h-0 flex-1 overflow-hidden">
        {tab === "config" ? (
          <div className="flex h-full min-h-0 flex-col overflow-hidden">
            <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-border bg-muted/20 px-5 py-2">
              <div className="flex flex-wrap items-center gap-3">
                <div className="flex items-center gap-1.5">
                  <Label
                    htmlFor="workspace-target"
                    className="text-xs font-normal text-muted-foreground"
                  >
                    Target
                  </Label>
                  <TargetSelect
                    id="workspace-target"
                    targets={compatibleTargets}
                    value={targetId}
                    onChange={setTargetId}
                    size="sm"
                    className="min-w-[180px]"
                  />
                </div>

                {project.target_type === "kubernetes" ? (
                  <div className="flex items-center gap-1.5">
                    <Label
                      htmlFor="workspace-namespace"
                      className="text-xs font-normal text-muted-foreground"
                    >
                      Namespace
                    </Label>
                    <Input
                      id="workspace-namespace"
                      value={namespace}
                      onChange={(e) => setNamespace(e.target.value)}
                      placeholder="default"
                      className="h-7 w-32 bg-background font-mono text-xs"
                    />
                  </div>
                ) : null}
              </div>

              <div className="flex items-center gap-2">
                {configDirty ? (
                  <>
                    <span className="text-xs text-amber-700 dark:text-amber-300">
                      Unsaved changes
                    </span>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={discardConfiguration}
                    >
                      <RotateCcw className="size-3.5" />
                      Discard
                    </Button>
                  </>
                ) : null}
                <Button
                  type="button"
                  variant={configDirty ? "default" : "outline"}
                  size="sm"
                  disabled={!configDirty}
                  onClick={saveConfiguration}
                >
                  <Save className="size-3.5" />
                  Save
                </Button>
              </div>
            </div>

            {deliveryChanged ? (
              <div className="flex shrink-0 items-center gap-2 border-b border-border bg-muted/35 px-5 py-1.5 text-xs text-muted-foreground">
                <Info className="size-3.5 shrink-0" />
                <span>
                  Target/namespace change applies on the next release. Active
                  workloads on{" "}
                  <span className="font-mono text-foreground">
                    {currentRelease.target_name}
                    {project.target_type === "kubernetes"
                      ? `/${currentRelease.snapshot_k8s_namespace}`
                      : ""}
                  </span>{" "}
                  remain untouched.
                </span>
              </div>
            ) : null}

            <div className="grid min-h-0 flex-1 lg:grid-cols-[minmax(0,1.65fr)_minmax(0,1fr)] lg:divide-x lg:divide-border">
              <div className="min-h-0 overflow-hidden">
                <ManifestEditor
                  projectName={project.name}
                  targetType={project.target_type}
                  value={manifest}
                  onChange={setManifest}
                  dirty={manifest !== project.manifest_yaml}
                />
              </div>
              <div className="min-h-0 overflow-y-auto bg-muted/10 p-4">
                <EnvSecretsPanel
                  envRows={envRows}
                  onEnvRowsChange={setEnvRows}
                  secretKeys={secretKeys}
                  onAddSecret={handleAddSecret}
                  onRemoveSecret={handleRemoveSecret}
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
          />
        ) : null}

        {tab === "settings" ? (
          <div className="h-full overflow-y-auto p-6">
            <div className="max-w-xl space-y-6">
              <form
                onSubmit={handleSaveDetails}
                className="space-y-4 rounded-xl border border-border bg-card p-5"
              >
                <h2 className="text-sm font-semibold">Project details</h2>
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
                <div className="grid grid-cols-2 gap-4 border-t border-border pt-3 text-xs">
                  <div>
                    <div className="text-muted-foreground">
                      Project identifier
                    </div>
                    <div className="mt-0.5 font-mono text-foreground">
                      {project.name}
                    </div>
                  </div>
                  <div>
                    <div className="text-muted-foreground">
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

              <section className="space-y-3 rounded-xl border border-destructive/30 bg-destructive/5 p-5">
                <h2 className="text-sm font-semibold text-destructive">
                  Delete project
                </h2>
                <p className="text-xs leading-relaxed text-muted-foreground">
                  {project.state === "inactive"
                    ? "Removes this project from the workspace list while keeping historical release audit records archived."
                    : "This project still has active or stopped workloads. Run Down first to release runtime resources before deleting."}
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
        hasUnsavedChanges={configDirty}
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
