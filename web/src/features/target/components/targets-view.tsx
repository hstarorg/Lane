import { useEffect, useMemo, useRef, useState, type FormEvent } from "react"
import { Link } from "react-router"
import {
  Boxes,
  Check,
  Container,
  Copy,
  KeyRound,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Server,
  Terminal,
  Trash2,
} from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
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
import { copyToClipboard } from "@/lib/utils"
import { formatLastSeen } from "../install"
import {
  targetStatusDotClass,
  targetStatusLabel,
  type IssuedAgentToken,
  type TargetProjectRef,
  type TargetRecord,
  type TargetType,
} from "../types"
import { CreateTargetDialog } from "./create-target-dialog"
import { TargetStatusBadge } from "./target-status-badge"
import { TokenDialog } from "./token-dialog"

const TARGET_NAME_RE = /^[a-z0-9][a-z0-9-]{0,47}[a-z0-9]$|^[a-z0-9]$/

interface TargetsViewProps {
  targets: TargetRecord[]
  projects: TargetProjectRef[]
  onRefreshTargets: () => Promise<void>
  onCreateTarget: (input: {
    name: string
    target_type: TargetType
    server_url?: string
  }) => Promise<{ target: TargetRecord; token: string }>
  onRenameTarget: (targetId: number, name: string) => Promise<TargetRecord>
  onGetToken: (
    targetId: number,
  ) => Promise<{ target: TargetRecord; token: string }>
  onResetToken: (
    targetId: number,
    serverUrl?: string,
  ) => Promise<{ target: TargetRecord; token: string }>
  onDeleteTarget: (targetId: number) => Promise<void>
}

export function TargetsView({
  targets,
  projects,
  onRefreshTargets,
  onCreateTarget,
  onRenameTarget,
  onGetToken,
  onResetToken,
  onDeleteTarget,
}: TargetsViewProps) {
  const { t } = useTranslation()
  const [query, setQuery] = useState("")
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [createOpen, setCreateOpen] = useState(false)
  const [issuedToken, setIssuedToken] = useState<IssuedAgentToken | null>(null)
  const [actionTarget, setActionTarget] = useState<TargetRecord | null>(null)
  const [renameOpen, setRenameOpen] = useState(false)
  const [renameInput, setRenameInput] = useState("")
  const [renameError, setRenameError] = useState<string | null>(null)
  const [resetConfirmOpen, setResetConfirmOpen] = useState(false)
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [loadingToken, setLoadingToken] = useState(false)
  const [refreshing, setRefreshing] = useState(false)
  const [copiedProjectId, setCopiedProjectId] = useState<string | null>(null)
  const copiedTimerRef = useRef<number | null>(null)

  useEffect(() => {
    return () => {
      if (copiedTimerRef.current !== null) {
        window.clearTimeout(copiedTimerRef.current)
      }
    }
  }, [])

  async function handleCopyProjectId(projectId: string) {
    if (!(await copyToClipboard(projectId))) return
    setCopiedProjectId(projectId)
    if (copiedTimerRef.current !== null) {
      window.clearTimeout(copiedTimerRef.current)
    }
    copiedTimerRef.current = window.setTimeout(() => {
      setCopiedProjectId(null)
      copiedTimerRef.current = null
    }, 1500)
  }

  useEffect(() => {
    const poll = () => {
      if (document.hidden) return
      void onRefreshTargets().catch(() => {})
    }
    poll()
    const timer = window.setInterval(poll, 5_000)
    document.addEventListener("visibilitychange", poll)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener("visibilitychange", poll)
    }
  }, [onRefreshTargets])

  async function handleRefresh() {
    setRefreshing(true)
    setActionError(null)
    try {
      await onRefreshTargets()
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : t("targets.errRefresh"),
      )
    } finally {
      setRefreshing(false)
    }
  }

  const sortedTargets = useMemo(
    () =>
      [...targets].sort((a, b) => {
        if (a.mode !== b.mode) return a.mode === "local" ? -1 : 1
        return a.name.localeCompare(b.name)
      }),
    [targets],
  )

  const filteredTargets = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return sortedTargets
    return sortedTargets.filter(
      (t) =>
        t.name.toLowerCase().includes(q) ||
        t.mode.toLowerCase().includes(q) ||
        (t.agent_info.hostname?.toLowerCase().includes(q) ?? false) ||
        t.runtime_version.toLowerCase().includes(q),
    )
  }, [sortedTargets, query])

  const projectsByTarget = useMemo(() => {
    const map = new Map<number, TargetProjectRef[]>()
    for (const p of projects) {
      for (const id of new Set([p.target_id, p.current_target_id])) {
        if (id === null) continue
        const list = map.get(id) ?? []
        list.push(p)
        map.set(id, list)
      }
    }
    return map
  }, [projects])

  const selectedTarget = useMemo(() => {
    if (selectedId !== null) {
      const exact = sortedTargets.find((t) => t.id === selectedId)
      if (exact) return exact
    }
    return sortedTargets[0] ?? null
  }, [sortedTargets, selectedId])

  const localCount = targets.filter((t) => t.mode === "local").length
  const agentCount = targets.length - localCount

  async function handleCreate(input: {
    name: string
    target_type: TargetType
    server_url: string
  }) {
    setActionError(null)
    const { target: created, token } = await onCreateTarget({
      name: input.name,
      target_type: input.target_type,
      server_url: input.server_url,
    })
    setSelectedId(created.id)
    setIssuedToken({
      targetId: created.id,
      targetName: created.name,
      targetType: created.target_type,
      reason: "created",
      token,
    })
  }

  async function openInstallCmd(target: TargetRecord) {
    setLoadingToken(true)
    setActionError(null)
    try {
      const { target: current, token } = await onGetToken(target.id)
      setIssuedToken({
        targetId: current.id,
        targetName: current.name,
        targetType: current.target_type,
        reason: "view",
        token,
      })
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : t("targets.errLoadInstallCmd"),
      )
    } finally {
      setLoadingToken(false)
    }
  }

  function openRename(target: TargetRecord) {
    setActionTarget(target)
    setRenameInput(target.name)
    setRenameError(null)
    setRenameOpen(true)
  }

  async function handleConfirmRename(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!actionTarget) return
    setRenameError(null)
    const slug = renameInput.trim().toLowerCase()
    if (slug === actionTarget.name) {
      setRenameOpen(false)
      return
    }
    if (!TARGET_NAME_RE.test(slug)) {
      setRenameError(t("targets.errNameFormat"))
      return
    }
    if (targets.some((item) => item.name === slug)) {
      setRenameError(t("targets.errNameExists", { name: slug }))
      return
    }
    setBusy(true)
    try {
      await onRenameTarget(actionTarget.id, slug)
      setRenameOpen(false)
      setNotice(t("targets.noticeRenamed", { name: slug }))
    } catch (err) {
      setRenameError(
        err instanceof Error ? err.message : t("targets.errRename"),
      )
    } finally {
      setBusy(false)
    }
  }

  function openResetToken(target: TargetRecord) {
    setActionTarget(target)
    setResetConfirmOpen(true)
  }

  async function handleConfirmResetToken() {
    if (!actionTarget) return
    setBusy(true)
    setActionError(null)
    try {
      const { target: updated, token } = await onResetToken(
        actionTarget.id,
        window.location.origin,
      )
      setResetConfirmOpen(false)
      setIssuedToken({
        targetId: updated.id,
        targetName: updated.name,
        targetType: updated.target_type,
        reason: "reset",
        token,
      })
      setNotice(t("targets.noticeSecretRotated", { name: updated.name }))
    } catch (err) {
      setResetConfirmOpen(false)
      setActionError(
        err instanceof Error ? err.message : t("targets.errRotate"),
      )
    } finally {
      setBusy(false)
    }
  }

  function openDelete(target: TargetRecord) {
    setActionTarget(target)
    setDeleteConfirmOpen(true)
  }

  async function handleConfirmDelete() {
    if (!actionTarget) return
    const deletedName = actionTarget.name
    setBusy(true)
    setActionError(null)
    try {
      await onDeleteTarget(actionTarget.id)
      setDeleteConfirmOpen(false)
      if (selectedId === actionTarget.id) {
        setSelectedId(null)
      }
      setNotice(t("targets.noticeDeleted", { name: deletedName }))
    } catch (err) {
      setDeleteConfirmOpen(false)
      setActionError(
        err instanceof Error ? err.message : t("targets.errDelete"),
      )
    } finally {
      setBusy(false)
    }
  }

  const attached = selectedTarget
    ? (projectsByTarget.get(selectedTarget.id) ?? [])
    : []
  const isLocal = selectedTarget?.mode === "local"
  const canDelete = Boolean(selectedTarget && !isLocal && attached.length === 0)
  const SelectedRuntimeIcon =
    selectedTarget?.target_type === "docker_compose" ? Container : Boxes

  return (
    <div className="h-full min-h-0 w-full overflow-y-auto bg-background">
      <div className="mx-auto max-w-5xl px-6 py-8">
        {/* Page Header */}
        <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
          <div className="space-y-1">
            <h1 className="text-xl font-semibold tracking-tight">
              {t("targets.title")}
            </h1>
            <p className="text-sm text-muted-foreground">
              {agentCount === 1
                ? t("targets.subtitleOne", {
                    local: localCount,
                    agent: agentCount,
                  })
                : t("targets.subtitleMany", {
                    local: localCount,
                    agent: agentCount,
                  })}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={refreshing}
              onClick={() => void handleRefresh()}
              className="text-muted-foreground hover:text-foreground"
            >
              <RefreshCw
                className={cn("size-3.5", refreshing && "animate-spin")}
              />
              {t("common.refresh")}
            </Button>
            <Button size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="size-3.5" />
              {t("targets.addTarget")}
            </Button>
          </div>
        </div>

        {actionError ? (
          <div
            role="alert"
            className="mt-5 flex items-center justify-between gap-3 rounded-lg border border-destructive/30 bg-destructive/5 px-4 py-2.5 text-sm text-destructive"
          >
            <span>{actionError}</span>
            <button
              type="button"
              onClick={() => setActionError(null)}
              className="text-xs underline underline-offset-2 opacity-80 hover:opacity-100"
            >
              {t("common.dismiss")}
            </button>
          </div>
        ) : null}

        {notice ? (
          <div
            role="status"
            className="mt-5 flex items-center justify-between gap-3 rounded-lg border border-teal-600/20 bg-teal-600/10 px-4 py-2.5 text-sm text-teal-800 dark:text-teal-200"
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
              {t("common.dismiss")}
            </button>
          </div>
        ) : null}

        {sortedTargets.length === 0 ? (
          <div className="py-16 text-center">
            <Server className="mx-auto size-8 text-muted-foreground/60" />
            <h2 className="mt-3 text-base font-semibold">
              {t("targets.emptyTitle")}
            </h2>
            <p className="mx-auto mt-1 max-w-md text-sm text-muted-foreground">
              {t("targets.emptyDesc")}
            </p>
            <Button
              className="mt-4"
              size="sm"
              onClick={() => setCreateOpen(true)}
            >
              <Plus className="size-3.5" />
              {t("targets.addTarget")}
            </Button>
          </div>
        ) : (
          <div className="mt-6 flex flex-col gap-8 md:flex-row">
            {/* Left List */}
            <aside
              aria-label={t("targets.listAria")}
              className="shrink-0 space-y-2.5 md:w-56"
            >
              {targets.length > 5 ? (
                <div className="relative">
                  <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
                  <Input
                    type="search"
                    placeholder={t("targets.filterPlaceholder")}
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    className="h-8 pl-8 text-xs"
                  />
                </div>
              ) : null}

              <ul className="flex gap-1 overflow-x-auto pb-1 md:flex-col md:overflow-visible md:pb-0">
                {filteredTargets.map((target) => {
                  const isActive = selectedTarget?.id === target.id
                  const statusTitle = targetStatusLabel(target.status)

                  return (
                    <li key={target.id} className="shrink-0 md:shrink">
                      <button
                        type="button"
                        title={statusTitle}
                        onClick={() => setSelectedId(target.id)}
                        className={cn(
                          "flex w-full cursor-pointer items-center gap-2 rounded-lg px-3 py-2 text-left text-sm transition-colors",
                          isActive
                            ? "bg-muted font-medium text-foreground"
                            : "text-muted-foreground hover:bg-muted/50 hover:text-foreground",
                        )}
                      >
                        <span
                          aria-label={statusTitle}
                          className={cn(
                            "size-2 shrink-0 rounded-full",
                            targetStatusDotClass(target.status),
                          )}
                        />
                        <span className="min-w-0 flex-1 truncate font-mono">
                          {target.name}
                        </span>
                      </button>
                    </li>
                  )
                })}
              </ul>
            </aside>

            {/* Right Detail */}
            {selectedTarget ? (
              <div className="min-w-0 flex-1 space-y-6">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <h2 className="truncate font-mono text-base font-semibold">
                        {selectedTarget.name}
                      </h2>
                      <TargetStatusBadge status={selectedTarget.status} />
                      <span className="rounded-md bg-muted px-2 py-0.5 text-xs text-muted-foreground">
                        {selectedTarget.mode}
                      </span>
                    </div>
                    <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                      <SelectedRuntimeIcon className="size-3.5 shrink-0" />
                      <span className="truncate">
                        {selectedTarget.runtime_version ||
                          (selectedTarget.target_type === "docker_compose"
                            ? "Docker Compose"
                            : "Kubernetes")}
                      </span>
                    </div>
                  </div>

                  {!isLocal ? (
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Button
                        type="button"
                        variant={
                          selectedTarget.status === "waiting"
                            ? "default"
                            : "outline"
                        }
                        size="sm"
                        disabled={loadingToken}
                        onClick={() => void openInstallCmd(selectedTarget)}
                      >
                        <Terminal className="size-3.5" />
                        {loadingToken
                          ? t("common.loading")
                          : t("targets.installCmd")}
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        onClick={() => openResetToken(selectedTarget)}
                        className="text-muted-foreground hover:text-foreground"
                      >
                        <KeyRound className="size-3.5" />
                        {t("targets.resetSecret")}
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        onClick={() => openRename(selectedTarget)}
                        className="text-muted-foreground hover:text-foreground"
                      >
                        <Pencil className="size-3.5" />
                        {t("targets.rename")}
                      </Button>
                      <span
                        className={cn(
                          "group relative inline-flex",
                          !canDelete && "cursor-not-allowed",
                        )}
                        tabIndex={!canDelete ? 0 : undefined}
                        aria-describedby={
                          !canDelete ? "delete-target-reason" : undefined
                        }
                      >
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          disabled={!canDelete}
                          onClick={() => openDelete(selectedTarget)}
                          className="text-muted-foreground hover:text-destructive"
                        >
                          <Trash2 className="size-3.5" />
                          {t("common.delete")}
                        </Button>
                        {!canDelete && attached.length > 0 ? (
                          <span
                            id="delete-target-reason"
                            role="tooltip"
                            className="pointer-events-none absolute right-0 bottom-full z-20 mb-2 w-max max-w-60 rounded-md border border-border bg-popover px-2.5 py-1.5 text-xs text-popover-foreground opacity-0 shadow-md transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100"
                          >
                            {attached.length === 1
                              ? t("targets.cannotDeleteOne")
                              : t("targets.cannotDeleteMany", {
                                  count: attached.length,
                                })}
                          </span>
                        ) : null}
                      </span>
                    </div>
                  ) : null}
                </div>

                {/* Node Details */}
                <dl className="grid grid-cols-1 gap-4 rounded-xl border border-border bg-muted/20 p-4 sm:grid-cols-2">
                  <div className="min-w-0">
                    <dt className="text-xs text-muted-foreground">
                      {t("targets.hostname")}
                    </dt>
                    <dd className="mt-1 break-all font-mono text-sm text-foreground">
                      {selectedTarget.agent_info.hostname || "—"}
                    </dd>
                  </div>
                  <div className="min-w-0">
                    <dt className="text-xs text-muted-foreground">
                      {t("targets.platform")}
                    </dt>
                    <dd className="mt-1 font-mono text-sm text-foreground">
                      {selectedTarget.agent_info.os &&
                      selectedTarget.agent_info.arch
                        ? `${selectedTarget.agent_info.os}/${selectedTarget.agent_info.arch}`
                        : "—"}
                    </dd>
                  </div>
                  <div className="min-w-0">
                    <dt className="text-xs text-muted-foreground">
                      {t("targets.lastHeartbeat")}
                    </dt>
                    <dd className="mt-1 text-sm text-foreground">
                      {isLocal
                        ? t("targets.builtInLocal")
                        : formatLastSeen(selectedTarget.last_seen_at)}
                    </dd>
                  </div>
                  <div className="min-w-0">
                    <dt className="text-xs text-muted-foreground">
                      {t("targets.agentVersion")}
                    </dt>
                    <dd className="mt-1 font-mono text-sm text-foreground">
                      {selectedTarget.agent_info.agent_version || "—"}
                    </dd>
                  </div>
                  <div className="min-w-0 sm:col-span-2">
                    <dt className="text-xs text-muted-foreground">
                      {t("targets.workDirectory")}
                    </dt>
                    <dd className="mt-1 break-all font-mono text-sm text-foreground">
                      {selectedTarget.agent_info.work_dir || "—"}
                    </dd>
                  </div>
                </dl>

                {/* Assigned Projects */}
                <section className="space-y-2.5">
                  <div className="flex items-center gap-2">
                    <h3 className="text-sm font-medium">
                      {t("targets.assignedProjects")}
                    </h3>
                    <span className="rounded-full bg-muted px-2 py-0.5 font-mono text-xs text-muted-foreground">
                      {attached.length}
                    </span>
                  </div>

                  {attached.length === 0 ? (
                    <p className="border-y border-border py-4 text-sm text-muted-foreground">
                      {t("targets.noAssignedProjects")}
                    </p>
                  ) : (
                    <ul className="divide-y divide-border border-y border-border">
                      {attached.map((project) => {
                        const isCopied = copiedProjectId === project.name
                        return (
                          <li
                            key={project.id}
                            className="flex items-center justify-between gap-3 py-2.5 text-sm"
                          >
                            <div className="flex min-w-0 items-center gap-2">
                              <span
                                className={cn(
                                  "size-2 shrink-0 rounded-full",
                                  project.state === "running"
                                    ? "bg-teal-600 dark:bg-teal-400"
                                    : project.state === "unhealthy"
                                      ? "bg-destructive"
                                      : project.state === "stopped"
                                        ? "bg-amber-500"
                                        : "bg-muted-foreground/40",
                                )}
                              />
                              <Link
                                to={`/projects/${project.name}`}
                                className="truncate font-medium underline-offset-4 hover:underline"
                              >
                                {project.display_name || project.name}
                              </Link>
                              <button
                                type="button"
                                onClick={() =>
                                  void handleCopyProjectId(project.name)
                                }
                                title={
                                  isCopied
                                    ? t("targets.copiedProjectId", {
                                        name: project.name,
                                      })
                                    : t("targets.clickToCopy", {
                                        name: project.name,
                                      })
                                }
                                className="group inline-flex shrink-0 cursor-pointer items-center gap-1 rounded px-1 py-0.5 font-mono text-xs text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
                              >
                                <span>({project.name})</span>
                                {isCopied ? (
                                  <Check className="size-3 text-teal-600 dark:text-teal-400" />
                                ) : (
                                  <Copy className="size-3 opacity-0 transition-opacity group-hover:opacity-100" />
                                )}
                              </button>
                            </div>
                            <span className="shrink-0 text-xs text-muted-foreground">
                              {t(`projects.state.${project.state}`)}
                            </span>
                          </li>
                        )
                      })}
                    </ul>
                  )}

                  {!isLocal && attached.length > 0 ? (
                    <p className="text-xs text-muted-foreground">
                      {t("targets.reassignHint")}
                    </p>
                  ) : null}
                </section>
              </div>
            ) : null}
          </div>
        )}
      </div>

      <CreateTargetDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        existingNames={targets.map((item) => item.name)}
        onCreate={handleCreate}
      />

      <TokenDialog
        key={
          issuedToken
            ? `${issuedToken.targetId}-${issuedToken.reason}-${issuedToken.token}`
            : "closed"
        }
        issued={issuedToken}
        onClose={() => setIssuedToken(null)}
        onRequestReset={
          issuedToken
            ? () => {
                const target = targets.find(
                  (item) => item.id === issuedToken.targetId,
                )
                setIssuedToken(null)
                if (target) openResetToken(target)
              }
            : undefined
        }
      />

      {/* Rename Dialog */}
      <Dialog open={renameOpen} onOpenChange={setRenameOpen}>
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>{t("targets.renameTitle")}</DialogTitle>
            <DialogDescription>
              {t("targets.renameDescBefore")}{" "}
              <span className="font-mono text-foreground">
                {actionTarget?.name}
              </span>
              .
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={handleConfirmRename} className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="rename-target-input">
                {t("targets.targetNameLabel")}
              </Label>
              <Input
                id="rename-target-input"
                value={renameInput}
                onChange={(e) => setRenameInput(e.target.value)}
                autoFocus
                className="h-9 font-mono text-sm"
              />
              {renameError ? (
                <p className="text-xs text-destructive">{renameError}</p>
              ) : null}
            </div>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setRenameOpen(false)}
              >
                {t("common.cancel")}
              </Button>
              <Button type="submit" disabled={busy}>
                {busy ? t("common.saving") : t("targets.saveName")}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* Reset Token Confirm */}
      <Dialog open={resetConfirmOpen} onOpenChange={setResetConfirmOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {t("targets.resetTitle", { name: actionTarget?.name ?? "" })}
            </DialogTitle>
            <DialogDescription>{t("targets.resetDesc")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setResetConfirmOpen(false)}
            >
              {t("common.cancel")}
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={busy}
              onClick={handleConfirmResetToken}
            >
              {busy ? t("targets.resetting") : t("targets.resetSecret")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Target Confirm */}
      <Dialog open={deleteConfirmOpen} onOpenChange={setDeleteConfirmOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {t("targets.deleteTitle", { name: actionTarget?.name ?? "" })}
            </DialogTitle>
            <DialogDescription>{t("targets.deleteDesc")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setDeleteConfirmOpen(false)}
            >
              {t("common.cancel")}
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={busy}
              onClick={handleConfirmDelete}
            >
              {busy ? t("common.deleting") : t("targets.deleteConfirm")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
