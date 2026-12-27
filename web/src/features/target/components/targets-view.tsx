import { useEffect, useMemo, useState, type FormEvent } from "react"
import { Link } from "react-router"
import {
  ArrowLeft,
  Boxes,
  Check,
  ChevronDown,
  ChevronRight,
  Container,
  KeyRound,
  MoreHorizontal,
  Pencil,
  Plus,
  RefreshCw,
  Terminal,
  Trash2,
} from "lucide-react"
import { cn } from "cn"
import { Button } from "@/components/ui/button"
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
import { formatLastSeen } from "../install"
import type {
  IssuedAgentToken,
  TargetProjectRef,
  TargetRecord,
  TargetType,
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
  onResetToken,
  onDeleteTarget,
}: TargetsViewProps) {
  const [expandedId, setExpandedId] = useState<number | null>(null)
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
  const [refreshing, setRefreshing] = useState(false)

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
        err instanceof Error ? err.message : "Failed to refresh targets.",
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

  const projectsByTarget = useMemo(() => {
    const map = new Map<number, TargetProjectRef[]>()
    for (const p of projects) {
      if (p.target_id === null) continue
      const list = map.get(p.target_id)
      if (list) list.push(p)
      else map.set(p.target_id, [p])
    }
    return map
  }, [projects])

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
    setExpandedId(created.id)
    setIssuedToken({
      targetName: created.name,
      targetType: created.target_type,
      reason: "created",
      token,
    })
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
      setRenameError("Use lowercase letters, numbers, and hyphens only.")
      return
    }
    if (targets.some((t) => t.name === slug)) {
      setRenameError(`Target "${slug}" already exists.`)
      return
    }
    setBusy(true)
    try {
      await onRenameTarget(actionTarget.id, slug)
      setRenameOpen(false)
      setNotice(`Renamed target to "${slug}".`)
    } catch (err) {
      setRenameError(
        err instanceof Error ? err.message : "Failed to rename target.",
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
        targetName: updated.name,
        targetType: updated.target_type,
        reason: "reset",
        token,
      })
      setNotice(
        `Token rotated for ${updated.name}. Previous agent sessions were disconnected.`,
      )
    } catch (err) {
      setResetConfirmOpen(false)
      setActionError(
        err instanceof Error ? err.message : "Failed to rotate token.",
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
      if (expandedId === actionTarget.id) setExpandedId(null)
      setNotice(`Deleted target "${deletedName}".`)
    } catch (err) {
      setDeleteConfirmOpen(false)
      setActionError(
        err instanceof Error ? err.message : "Failed to delete target.",
      )
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="h-full min-h-0 w-full overflow-y-auto bg-background">
      <div className="mx-auto max-w-4xl space-y-6 px-6 py-8">
        <Link
          to="/projects"
          className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"
        >
          <ArrowLeft className="size-4" />
          Projects
        </Link>

        <div className="flex flex-wrap items-end justify-between gap-4">
          <div className="space-y-1">
            <h1 className="text-xl font-semibold tracking-tight">Targets</h1>
            <p className="text-sm text-muted-foreground">
              {localCount} built-in local, {agentCount} remote HTTP{" "}
              {agentCount === 1 ? "agent" : "agents"}. Click any row to inspect
              runtime details and assigned projects.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="outline"
              disabled={refreshing}
              onClick={() => void handleRefresh()}
            >
              <RefreshCw
                className={cn("size-4", refreshing && "animate-spin")}
              />
              Refresh
            </Button>
            <Button onClick={() => setCreateOpen(true)}>
              <Plus className="size-4" />
              Add target
            </Button>
          </div>
        </div>

        {actionError ? (
          <div
            role="alert"
            className="flex items-center justify-between gap-3 rounded-lg border border-destructive/30 bg-destructive/5 px-4 py-2.5 text-sm text-destructive"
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
            className="flex items-center justify-between gap-3 rounded-lg border border-teal-600/20 bg-teal-600/10 px-4 py-2.5 text-sm text-teal-800 dark:text-teal-200"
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

        {sortedTargets.length === 0 ? (
          <div className="border-y border-border py-12 text-center">
            <p className="text-sm font-medium text-foreground">
              No targets configured yet
            </p>
            <p className="mt-1 text-sm text-muted-foreground">
              Start Lane with Docker socket or in Kubernetes for built-in local
              targets, or add a remote HTTP agent target now.
            </p>
          </div>
        ) : (
        <ul className="divide-y divide-border border-y border-border">
          {sortedTargets.map((target) => {
            const expanded = expandedId === target.id
            const attached = projectsByTarget.get(target.id) ?? []
            const isLocal = target.mode === "local"
            const canDelete = !isLocal && attached.length === 0
            const RuntimeIcon =
              target.target_type === "docker_compose" ? Container : Boxes
            const dotClass =
              target.status === "online"
                ? "bg-teal-600 dark:bg-teal-400"
                : target.status === "waiting"
                  ? "bg-sky-500"
                  : "bg-destructive"

            return (
              <li key={target.id}>
                <div className="flex items-center gap-3 py-3.5">
                  <button
                    type="button"
                    aria-expanded={expanded}
                    onClick={() =>
                      setExpandedId(expanded ? null : target.id)
                    }
                    className="grid min-w-0 flex-1 grid-cols-1 items-center gap-2 text-left sm:grid-cols-[minmax(0,1.5fr)_minmax(0,1.4fr)_auto_auto]"
                  >
                    <div className="flex min-w-0 items-center gap-2.5">
                      {expanded ? (
                        <ChevronDown className="size-4 shrink-0 text-muted-foreground" />
                      ) : (
                        <ChevronRight className="size-4 shrink-0 text-muted-foreground" />
                      )}
                      <span
                        aria-hidden="true"
                        className={cn(
                          "size-2 shrink-0 rounded-full",
                          dotClass,
                        )}
                      />
                      <span
                        title={target.name}
                        className="truncate font-mono text-sm font-medium text-foreground"
                      >
                        {target.name}
                      </span>
                      <span className="shrink-0 text-xs text-muted-foreground">
                        {target.mode}
                      </span>
                    </div>

                    <div className="flex min-w-0 items-center gap-2 pl-6 text-sm text-muted-foreground sm:pl-0">
                      <RuntimeIcon className="size-4 shrink-0" />
                      <span
                        title={
                          target.runtime_version ||
                          (target.target_type === "docker_compose"
                            ? "Docker Compose"
                            : "Kubernetes")
                        }
                        className="truncate"
                      >
                        {target.runtime_version ||
                          (target.target_type === "docker_compose"
                            ? "Docker Compose"
                            : "Kubernetes")}
                      </span>
                    </div>

                    <div className="pl-6 text-xs text-muted-foreground sm:pl-0">
                      {attached.length}{" "}
                      {attached.length === 1 ? "project" : "projects"}
                    </div>

                    <div className="pl-6 sm:pl-0 sm:text-right">
                      <TargetStatusBadge status={target.status} />
                    </div>
                  </button>

                  <div className="flex shrink-0 items-center gap-1">
                    {target.status === "waiting" ? (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        onClick={() => openResetToken(target)}
                      >
                        <Terminal className="size-3.5" />
                        Install cmd
                      </Button>
                    ) : null}

                    {!isLocal ? (
                      <DropdownMenu>
                        <DropdownMenuTrigger
                          render={
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon-sm"
                              aria-label={`Actions for ${target.name}`}
                            />
                          }
                        >
                          <MoreHorizontal className="size-4" />
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" className="w-44">
                          <DropdownMenuItem onClick={() => openRename(target)}>
                            <Pencil className="size-4" />
                            Rename
                          </DropdownMenuItem>
                          <DropdownMenuItem
                            onClick={() => openResetToken(target)}
                          >
                            <KeyRound className="size-4" />
                            Reset token
                          </DropdownMenuItem>
                          <DropdownMenuSeparator />
                          <DropdownMenuItem
                            variant="destructive"
                            disabled={!canDelete}
                            onClick={() => openDelete(target)}
                          >
                            <Trash2 className="size-4" />
                            Delete
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    ) : (
                      <span className="w-7" aria-hidden="true" />
                    )}
                  </div>
                </div>

                {expanded ? (
                  <div className="space-y-4 border-t border-border/60 bg-muted/20 px-6 py-4">
                    <dl className="grid grid-cols-2 gap-x-6 gap-y-3 sm:flex sm:flex-wrap sm:gap-x-10">
                      <div className="min-w-0">
                        <dt className="text-xs text-muted-foreground">
                          Hostname
                        </dt>
                        <dd className="mt-0.5 break-all font-mono text-sm text-foreground">
                          {target.agent_info.hostname || "—"}
                        </dd>
                      </div>
                      <div className="min-w-0">
                        <dt className="text-xs text-muted-foreground">
                          Platform
                        </dt>
                        <dd className="mt-0.5 font-mono text-sm text-foreground">
                          {target.agent_info.os && target.agent_info.arch
                            ? `${target.agent_info.os}/${target.agent_info.arch}`
                            : "—"}
                        </dd>
                      </div>
                      <div className="min-w-0">
                        <dt className="text-xs text-muted-foreground">
                          Last heartbeat
                        </dt>
                        <dd className="mt-0.5 text-sm text-foreground">
                          {isLocal
                            ? "Built-in local"
                            : formatLastSeen(target.last_seen_at)}
                        </dd>
                      </div>
                      <div className="min-w-0">
                        <dt className="text-xs text-muted-foreground">
                          Agent
                        </dt>
                        <dd className="mt-0.5 font-mono text-sm text-foreground">
                          {target.agent_info.agent_version || "—"}
                        </dd>
                      </div>
                      <div className="col-span-2 min-w-0">
                        <dt className="text-xs text-muted-foreground">
                          Work dir
                        </dt>
                        <dd className="mt-0.5 break-all font-mono text-sm text-foreground">
                          {target.agent_info.work_dir || "—"}
                        </dd>
                      </div>
                    </dl>

                    <div className="flex flex-wrap items-center gap-2 border-t border-border/60 pt-3 text-xs">
                      <span className="text-muted-foreground">
                        Assigned projects:
                      </span>
                      {attached.length === 0 ? (
                        <span className="text-muted-foreground">None</span>
                      ) : (
                        attached.map((project) => (
                          <Link
                            key={project.id}
                            to={`/projects/${project.name}`}
                            className="inline-flex items-center gap-1.5 rounded-md border border-border bg-background px-2 py-1 font-mono text-xs text-foreground transition-colors hover:bg-muted"
                          >
                            <span
                              className={cn(
                                "size-1.5 rounded-full",
                                project.state === "running"
                                  ? "bg-teal-600 dark:bg-teal-400"
                                  : project.state === "stopped"
                                    ? "bg-amber-500"
                                    : "bg-muted-foreground/40",
                              )}
                            />
                            {project.name}
                          </Link>
                        ))
                      )}
                    </div>

                    {!isLocal && attached.length > 0 ? (
                      <p className="text-xs text-muted-foreground">
                        Reassign the projects above to another target before
                        deleting this node.
                      </p>
                    ) : null}
                  </div>
                ) : null}
              </li>
            )
          })}
        </ul>
        )}
      </div>

      <CreateTargetDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        existingNames={targets.map((t) => t.name)}
        onCreate={handleCreate}
      />

      <TokenDialog
        key={issuedToken?.token ?? "closed"}
        issued={issuedToken}
        onClose={() => setIssuedToken(null)}
      />

      {/* Rename Dialog */}
      <Dialog open={renameOpen} onOpenChange={setRenameOpen}>
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>Rename target</DialogTitle>
            <DialogDescription>
              Update the identifier for{" "}
              <span className="font-mono text-foreground">
                {actionTarget?.name}
              </span>
              .
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={handleConfirmRename} className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="rename-target-input">Target name</Label>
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
                Cancel
              </Button>
              <Button type="submit" disabled={busy}>
                {busy ? "Saving..." : "Save name"}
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
              Reset agent token for {actionTarget?.name}?
            </DialogTitle>
            <DialogDescription>
              The current token is revoked immediately and any active HTTP
              long-polling session will be disconnected with 401. You must update
              the remote agent with the newly generated token.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setResetConfirmOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={busy}
              onClick={handleConfirmResetToken}
            >
              {busy ? "Resetting..." : "Reset token"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Target Confirm */}
      <Dialog open={deleteConfirmOpen} onOpenChange={setDeleteConfirmOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Delete target {actionTarget?.name}?</DialogTitle>
            <DialogDescription>
              Revokes the agent token and disconnects any active session.
              Historical deployment logs remain preserved.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setDeleteConfirmOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={busy}
              onClick={handleConfirmDelete}
            >
              {busy ? "Deleting..." : "Delete target"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
