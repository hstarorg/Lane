import {
  lazy,
  Suspense,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
} from "react"
import { Link, useNavigate } from "react-router"
import { useTranslation } from "react-i18next"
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
import { Button } from "@/components/ui/button"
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
import { useProjectStore } from "../store-context"
import {
  formatTargetType,
  type Project,
  type Release,
  type ServiceRuntime,
} from "../types"
import { EnvSecretsPanel, type EnvRow } from "./env-secrets-panel"
import { useProjectRuntime } from "../use-project-runtime"
import { ReleasesPanel } from "./releases-panel"
import {
  ALL_SERVICES,
  ServiceStatusStrip,
  WorkspaceTerminal,
} from "./runtime-panel"
import { ProjectStateBadge } from "./state-badge"
import { TargetSelect } from "./target-select"

const ManifestEditor = lazy(() => import("./manifest-editor"))
const ContainerTerminalDialog = lazy(
  () => import("./container-terminal-dialog"),
)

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
  const { t } = useTranslation()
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
    return false
  }, [manifest, targetId, namespace, envRows, project])

  const deliveryChanged =
    currentDeployment !== undefined &&
    (targetId !== currentDeployment.target_id ||
      (project.target_type === "kubernetes" &&
        (namespace.trim() || "default") !==
          currentDeployment.snapshot_k8s_namespace))

  const isDeploying = runningDeployment !== null
  const targetReady = Boolean(selectedTarget && selectedTarget.is_online)
  const deployDisabledReason = !selectedTarget
    ? t("projects.workspace.selectTargetFirst")
    : !selectedTarget.is_online
      ? t("projects.workspace.targetOffline")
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
    })
    setEnvRows(envRecordToRows(updated.env_vars))
    setPanelResetVersion((v) => v + 1)
  }

  async function saveConfiguration() {
    setBusy(true)
    setActionError(null)
    try {
      await persistConfiguration()
      setNotice(t("projects.workspace.noticeSaved"))
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : t("projects.workspace.errSave"),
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
    setPanelResetVersion((v) => v + 1)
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
        err instanceof Error ? err.message : t("projects.workspace.errDeploy"),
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
        setNotice(t("projects.workspace.noticeStarted"))
      } else if (action === "restart") {
        setNotice(t("projects.workspace.noticeRestarted"))
      } else if (action === "stop") {
        setNotice(t("projects.workspace.noticeStopped"))
      } else {
        setDownConfirmOpen(false)
        setNotice(t("projects.workspace.noticeDown"))
      }
      void refreshRuntime()
    } catch (err) {
      setDownConfirmOpen(false)
      setActionError(
        err instanceof Error
          ? err.message
          : t("projects.workspace.errAction", { action }),
      )
    } finally {
      setBusy(false)
    }
  }

  async function handleCancelDeployment(deployId: number) {
    setActionError(null)
    try {
      await cancelRelease(deployId)
      setNotice(t("projects.workspace.noticeCancelRequested"))
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : t("projects.workspace.errCancel"),
      )
    }
  }

  function handleLoadSnapshot(entry: Release) {
    setManifest(entry.snapshot_manifest)
    setEnvRows(envRecordToRows(entry.snapshot_env_vars))
    setPanelResetVersion((v) => v + 1)
    setHistoryOpen(false)
    setEditing(true)
    setNotice(t("projects.workspace.noticeRestored"))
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
      setNotice(t("projects.workspace.noticeDetailsUpdated"))
    } catch (err) {
      setActionError(
        err instanceof Error
          ? err.message
          : t("projects.workspace.errUpdateDetails"),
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
        err instanceof Error ? err.message : t("projects.workspace.errDelete"),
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
              aria-label={t("projects.workspace.backToProjects")}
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
                    {t("projects.workspace.addTargetInline")}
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
                    aria-label={t("projects.workspace.k8sNamespaceAria")}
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
                  title={t("projects.workspace.viewLiveProgress")}
                >
                  <LoaderCircle className="size-3.5 animate-spin" />
                  {t("projects.workspace.deploying")}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => handleCancelDeployment(runningDeployment.id)}
                >
                  <Ban className="size-3.5" />
                  {t("common.cancel")}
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
                      {t("projects.workspace.discard")}
                    </Button>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={busy}
                      onClick={saveConfiguration}
                    >
                      <Save className="size-3.5" />
                      {t("common.save")}
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      disabled={busy || !targetReady}
                      title={deployDisabledReason}
                      onClick={handleDeploy}
                    >
                      <Rocket className="size-3.5" />
                      {t("projects.workspace.saveAndDeploy")}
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
                        {t("projects.workspace.closeEditor")}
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
                          {t("projects.workspace.deploy")}
                        </>
                      ) : (
                        <>
                          <CloudDownload className="size-3.5" />
                          {t("projects.workspace.update")}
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
                  {t("common.edit")}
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
                    {t("projects.workspace.deploy")}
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
                      {t("projects.workspace.start")}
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
                        {t("projects.workspace.update")}
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => setDownConfirmOpen(true)}
                        className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-[0.8rem] font-medium text-destructive transition-colors hover:bg-destructive/10 disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <Trash2 className="size-3.5" />
                        {t("projects.workspace.down")}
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
                      {t("projects.workspace.update")}
                    </Button>
                    <div className="inline-flex h-7 items-center divide-x divide-border overflow-hidden rounded-[min(var(--radius-md),12px)] border border-border bg-background shadow-2xs">
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => handleRuntimeAction("restart")}
                        className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-[0.8rem] font-medium text-foreground transition-colors hover:bg-muted disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <RefreshCw className="size-3.5 text-muted-foreground" />
                        {t("projects.workspace.restart")}
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => handleRuntimeAction("stop")}
                        className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-[0.8rem] font-medium text-foreground transition-colors hover:bg-muted disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <Square className="size-3 text-muted-foreground" />
                        {t("projects.workspace.stop")}
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => setDownConfirmOpen(true)}
                        className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-[0.8rem] font-medium text-destructive transition-colors hover:bg-destructive/10 disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <Trash2 className="size-3.5" />
                        {t("projects.workspace.down")}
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
              title={t("projects.workspace.historyTooltip")}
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
                    aria-label={t("projects.workspace.latestFailedAria")}
                    className="absolute -top-0.5 -right-0.5 size-1.5 rounded-full bg-destructive ring-2 ring-background"
                  />
                ) : null}
              </span>
              <span className="hidden sm:inline">
                {t("projects.workspace.history")}
              </span>
              <span className="font-mono text-xs tabular-nums">
                {history.length > 0 ? history.length : ""}
              </span>
            </Button>

            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={t("projects.workspace.projectSettings")}
              title={t("projects.workspace.projectSettings")}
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
            {t("projects.workspace.targetSwitchBefore")}{" "}
            <span className="font-mono text-foreground">
              {currentDeployment.target_name}
              {project.target_type === "kubernetes"
                ? `/${currentDeployment.snapshot_k8s_namespace}`
                : ""}
            </span>{" "}
            {t("projects.workspace.targetSwitchAfter")}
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
            {t("common.dismiss")}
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
            {t("common.dismiss")}
          </button>
        </div>
      ) : null}

      {/* Main Body: Spacious Full-Width Logs (default) OR Framed Editor Cards (when editing) */}
      {editing ? (
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden bg-muted/45 dark:bg-sidebar/60">
          <div className="grid min-h-0 flex-1 gap-3 overflow-y-auto p-3.5 lg:grid-cols-[minmax(0,1.55fr)_minmax(0,1fr)] lg:overflow-hidden">
            <div className="min-h-[340px] min-w-0 overflow-hidden lg:min-h-0">
              <Suspense fallback={<span role="status">{t("common.loading")}</span>}>
                <ManifestEditor
                  projectName={project.name}
                  targetType={project.target_type}
                  value={manifest}
                  onChange={setManifest}
                  dirty={manifest !== project.manifest_yaml}
                />
              </Suspense>
            </div>

            <div className="min-h-[280px] min-w-0 overflow-hidden lg:min-h-0">
              <EnvSecretsPanel
                projectName={project.name}
                targetType={project.target_type}
                envRows={envRows}
                onEnvRowsChange={setEnvRows}
                resetVersion={panelResetVersion}
              />
            </div>
          </div>

          {/* Optional theme-aware collapsible live logs drawer while editing */}
          {project.state !== "inactive" ? (
            <div className="shrink-0 border-t border-border bg-background/90">
              <button
                type="button"
                aria-expanded={peekTerminalOpen}
                onClick={() => setPeekTerminalOpen((v) => !v)}
                className="flex h-9 w-full cursor-pointer items-center justify-between gap-2 px-5 text-xs font-medium text-muted-foreground transition-colors hover:bg-muted/50 hover:text-foreground"
              >
                <span className="inline-flex items-center gap-2">
                  <Terminal className="size-3.5" />
                  <span>{t("projects.workspace.liveLogs")}</span>
                </span>
                {peekTerminalOpen ? (
                  <ChevronDown className="size-3.5" />
                ) : (
                  <ChevronUp className="size-3.5" />
                )}
              </button>
              {peekTerminalOpen ? (
                <div className="h-64 overflow-hidden border-t border-border/70 bg-muted/45 p-3 dark:bg-sidebar/60">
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
            <DialogTitle>{t("projects.workspace.historyDialogTitle")}</DialogTitle>
            <DialogDescription className="mt-1">
              {t("projects.workspace.historyDialogDesc")}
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
            <DialogTitle>{t("projects.workspace.settingsDialogTitle")}</DialogTitle>
            <DialogDescription>
              {t("projects.workspace.settingsDialogDesc")}
            </DialogDescription>
          </DialogHeader>

          <form onSubmit={handleSaveDetails} className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="settings-display-name">
                {t("projects.workspace.displayName")}
              </Label>
              <Input
                id="settings-display-name"
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                className="h-9"
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="settings-description">
                {t("projects.workspace.description")}
              </Label>
              <Input
                id="settings-description"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                className="h-9"
              />
            </div>
            <div className="grid grid-cols-2 gap-4 rounded-lg border border-border bg-muted/25 p-3 text-xs">
              <div>
                <div className="text-muted-foreground">
                  {t("projects.workspace.identifier")}
                </div>
                <div className="mt-0.5 font-mono text-foreground">
                  {project.name}
                </div>
              </div>
              <div>
                <div className="text-muted-foreground">
                  {t("projects.workspace.type")}
                </div>
                <div className="mt-0.5 text-foreground">
                  {formatTargetType(project.target_type)}
                </div>
              </div>
            </div>
            <div className="flex justify-end">
              <Button type="submit" size="sm" disabled={busy}>
                {t("projects.workspace.saveDetails")}
              </Button>
            </div>
          </form>

          <section className="space-y-2.5 border-t border-border pt-4">
            <h3 className="text-sm font-semibold text-destructive">
              {t("projects.workspace.deleteProject")}
            </h3>
            <p className="text-xs leading-relaxed text-muted-foreground">
              {isDeploying
                ? t("projects.workspace.deploying")
                : project.state === "inactive"
                  ? t("projects.workspace.deleteHintInactive")
                  : t("projects.workspace.deleteHintActive")}
            </p>
            <Button
              type="button"
              variant="destructive"
              size="sm"
              disabled={busy || isDeploying || project.state !== "inactive"}
              onClick={handleDeleteProject}
            >
              {t("projects.workspace.deleteProject")}
            </Button>
          </section>
        </DialogContent>
      </Dialog>

      {/* Down Confirmation Dialog */}
      <Dialog open={downConfirmOpen} onOpenChange={setDownConfirmOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {t("projects.workspace.downTitle", {
                name: project.display_name || project.name,
              })}
            </DialogTitle>
            <DialogDescription>
              {project.target_type === "docker_compose"
                ? t("projects.workspace.downDescCompose", {
                    name: project.name,
                  })
                : t("projects.workspace.downDescK8s", {
                    name: project.name,
                    namespace: project.k8s_namespace,
                  })}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setDownConfirmOpen(false)}
            >
              {t("common.cancel")}
            </Button>
            <Button
              type="button"
              variant="destructive"
              onClick={() => handleRuntimeAction("down")}
            >
              {t("projects.workspace.runDown")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

export function ProjectNotFound({ name }: { name: string }) {
  const { t } = useTranslation()
  return (
    <div className="flex h-full flex-col items-center justify-center px-6 text-center">
      <h1 className="text-lg font-semibold">{t("projects.notFoundTitle")}</h1>
      <p className="mt-1 text-sm text-muted-foreground">
        {t("projects.notFoundBefore")}{" "}
        <span className="font-mono">{name}</span> {t("projects.notFoundAfter")}
      </p>
      <div className="mt-4">
        <Button nativeButton={false} render={<Link to="/projects" />} variant="outline" size="sm">
          {t("projects.backToOverview")}
        </Button>
      </div>
    </div>
  )
}
