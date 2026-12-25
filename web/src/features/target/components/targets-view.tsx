import { useMemo, useState, type FormEvent } from "react"
import { Link } from "react-router"
import {
  AlertTriangle,
  ArrowLeft,
  Boxes,
  Check,
  ChevronRight,
  Clock,
  Container,
  Cpu,
  KeyRound,
  Plus,
  Search,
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
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { formatLastSeen, generateSecretHex } from "../install"
import type {
  IssuedAgentToken,
  TargetProjectRef,
  TargetRecord,
  TargetStatus,
  TargetType,
} from "../types"
import { CreateTargetDialog } from "./create-target-dialog"
import { TargetStatusBadge } from "./target-status-badge"
import { TokenDialog } from "./token-dialog"

type StatusFilter = "all" | TargetStatus

const STATUS_FILTERS: { value: StatusFilter; label: string }[] = [
  { value: "all", label: "All" },
  { value: "online", label: "Online" },
  { value: "waiting", label: "Waiting" },
  { value: "offline", label: "Offline" },
]

interface TargetsViewProps {
  targets: TargetRecord[]
  projects: TargetProjectRef[]
  onCreateTarget: (input: {
    name: string
    target_type: TargetType
  }) => TargetRecord
  onRenameTarget: (targetId: number, name: string) => void
  onResetToken: (targetId: number) => void
  onDeleteTarget: (targetId: number) => void
}

export function TargetsView({
  targets,
  projects,
  onCreateTarget,
  onRenameTarget,
  onResetToken,
  onDeleteTarget,
}: TargetsViewProps) {
  const [query, setQuery] = useState("")
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all")
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [createOpen, setCreateOpen] = useState(false)
  const [issuedToken, setIssuedToken] = useState<IssuedAgentToken | null>(null)
  const [resetConfirmOpen, setResetConfirmOpen] = useState(false)
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)

  const sortedTargets = useMemo(() => {
    const q = query.trim().toLowerCase()
    return [...targets]
      .sort((a, b) => {
        if (a.mode !== b.mode) return a.mode === "local" ? -1 : 1
        return a.name.localeCompare(b.name)
      })
      .filter((t) => {
        if (statusFilter !== "all" && t.status !== statusFilter) return false
        if (!q) return true
        return (
          t.name.toLowerCase().includes(q) ||
          t.agent_info.hostname.toLowerCase().includes(q) ||
          t.runtime_version.toLowerCase().includes(q)
        )
      })
  }, [targets, query, statusFilter])

  const selectedTarget = useMemo(
    () =>
      selectedId === null
        ? null
        : (targets.find((t) => t.id === selectedId) ?? null),
    [targets, selectedId],
  )

  const attachedProjects = useMemo(() => {
    if (!selectedTarget) return []
    return projects.filter((p) => p.target_id === selectedTarget.id)
  }, [projects, selectedTarget])

  const projectCountByTarget = useMemo(() => {
    const map = new Map<number, number>()
    for (const p of projects) {
      map.set(p.target_id, (map.get(p.target_id) ?? 0) + 1)
    }
    return map
  }, [projects])

  function handleCreate(input: {
    name: string
    target_type: TargetType
    server_url: string
  }) {
    const created = onCreateTarget({
      name: input.name,
      target_type: input.target_type,
    })
    setSelectedId(created.id)
    setIssuedToken({
      targetName: created.name,
      targetType: created.target_type,
      reason: "created",
      secret: generateSecretHex(),
      initialServerUrl: input.server_url,
    })
  }

  function handleConfirmResetToken() {
    if (!selectedTarget) return
    onResetToken(selectedTarget.id)
    setResetConfirmOpen(false)
    setIssuedToken({
      targetName: selectedTarget.name,
      targetType: selectedTarget.target_type,
      reason: "reset",
      secret: generateSecretHex(),
      initialServerUrl: window.location.origin,
    })
    setNotice(
      `Token rotated for ${selectedTarget.name}. Active agent sessions were disconnected.`,
    )
  }

  function handleConfirmDelete() {
    if (!selectedTarget) return
    const deletedName = selectedTarget.name
    onDeleteTarget(selectedTarget.id)
    setDeleteConfirmOpen(false)
    setSelectedId(null)
    setNotice(`Removed target "${deletedName}".`)
  }

  return (
    <div className="flex h-full min-h-0 w-full flex-col overflow-hidden lg:flex-row">
      {/* Left Rail */}
      <aside
        aria-label="Targets sidebar"
        className={cn(
          "h-full w-full shrink-0 flex-col border-r border-border bg-muted/20 lg:flex lg:w-72 xl:w-80",
          selectedTarget ? "hidden" : "flex",
        )}
      >
        <div className="shrink-0 space-y-2.5 border-b border-border p-3">
          <Button
            type="button"
            size="default"
            onClick={() => setCreateOpen(true)}
            className="w-full justify-center"
          >
            <Plus className="size-4" />
            Add target
          </Button>

          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="search"
              placeholder="Search targets..."
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              className="h-9 bg-background pl-8 text-sm"
            />
          </div>

          <div
            role="tablist"
            aria-label="Filter targets by status"
            className="grid grid-cols-4 gap-0.5 rounded-lg border border-border bg-background p-0.5"
          >
            {STATUS_FILTERS.map((item) => {
              const active = statusFilter === item.value
              return (
                <button
                  key={item.value}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  onClick={() => setStatusFilter(item.value)}
                  className={cn(
                    "rounded-md py-1 text-xs font-medium transition-colors",
                    active
                      ? "bg-muted text-foreground"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {item.label}
                </button>
              )
            })}
          </div>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-2">
          {sortedTargets.length === 0 ? (
            <div className="px-3 py-10 text-center text-sm text-muted-foreground">
              No matching targets.
            </div>
          ) : (
            <ul className="space-y-1">
              {sortedTargets.map((target) => {
                const active = selectedTarget?.id === target.id
                const RuntimeIcon =
                  target.target_type === "docker_compose" ? Container : Boxes
                const count = projectCountByTarget.get(target.id) ?? 0
                const dotClass =
                  target.status === "online"
                    ? "bg-teal-600 dark:bg-teal-400"
                    : target.status === "waiting"
                      ? "bg-sky-500"
                      : "bg-destructive"

                return (
                  <li key={target.id}>
                    <button
                      type="button"
                      onClick={() => setSelectedId(target.id)}
                      className={cn(
                        "flex w-full flex-col gap-1 rounded-lg px-3 py-2.5 text-left transition-colors",
                        active
                          ? "bg-background text-foreground shadow-xs ring-1 ring-border"
                          : "text-foreground/90 hover:bg-background/70",
                      )}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex min-w-0 items-center gap-2">
                          <span
                            aria-label={target.status}
                            className={cn(
                              "size-2 shrink-0 rounded-full",
                              dotClass,
                            )}
                          />
                          <span className="truncate font-mono text-sm font-medium">
                            {target.name}
                          </span>
                        </div>
                        <span className="shrink-0 rounded bg-muted px-1.5 py-0.5 text-xs font-medium text-muted-foreground">
                          {target.mode}
                        </span>
                      </div>

                      <div className="flex items-center justify-between gap-2 pl-4 text-xs text-muted-foreground">
                        <span className="flex min-w-0 items-center gap-1.5">
                          <RuntimeIcon className="size-3.5 shrink-0" />
                          <span className="truncate">
                            {target.target_type === "docker_compose"
                              ? "Docker Compose"
                              : "Kubernetes"}
                          </span>
                        </span>
                        <span className="shrink-0">
                          {count} {count === 1 ? "project" : "projects"}
                        </span>
                      </div>
                    </button>
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      </aside>

      {/* Right Detail / Overview Stage */}
      <main
        className={cn(
          "min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background lg:flex",
          selectedTarget ? "flex" : "hidden",
        )}
      >
        {selectedTarget ? (
          <TargetDetailPane
            key={selectedTarget.id}
            target={selectedTarget}
            attachedProjects={attachedProjects}
            existingNames={targets.map((t) => t.name)}
            notice={notice}
            onBackToOverview={() => setSelectedId(null)}
            onDismissNotice={() => setNotice(null)}
            onRename={(nextName) => {
              onRenameTarget(selectedTarget.id, nextName)
              setNotice(`Renamed target to "${nextName}".`)
            }}
            onOpenResetToken={() => setResetConfirmOpen(true)}
            onOpenDelete={() => setDeleteConfirmOpen(true)}
          />
        ) : (
          <TargetsOverviewPane
            targets={sortedTargets}
            allTargets={targets}
            projects={projects}
            projectCountByTarget={projectCountByTarget}
            notice={notice}
            onDismissNotice={() => setNotice(null)}
            onSelectTarget={(id) => setSelectedId(id)}
            onAddTarget={() => setCreateOpen(true)}
          />
        )}
      </main>

      <CreateTargetDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        existingNames={targets.map((t) => t.name)}
        onCreate={handleCreate}
      />

      <TokenDialog
        key={issuedToken?.secret ?? "closed"}
        issued={issuedToken}
        onClose={() => setIssuedToken(null)}
      />

      {/* Reset Token Confirm */}
      <Dialog open={resetConfirmOpen} onOpenChange={setResetConfirmOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Reset agent token for {selectedTarget?.name}?</DialogTitle>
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
              onClick={handleConfirmResetToken}
            >
              Reset token
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Target Confirm */}
      <Dialog open={deleteConfirmOpen} onOpenChange={setDeleteConfirmOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Delete target {selectedTarget?.name}?</DialogTitle>
            <DialogDescription>
              Revokes the agent token and disconnects any active session.
              Historical release audit records remain preserved.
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
              onClick={handleConfirmDelete}
            >
              Delete target
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

interface TargetsOverviewPaneProps {
  targets: TargetRecord[]
  allTargets: TargetRecord[]
  projects: TargetProjectRef[]
  projectCountByTarget: Map<number, number>
  notice: string | null
  onDismissNotice: () => void
  onSelectTarget: (id: number) => void
  onAddTarget: () => void
}

function TargetsOverviewPane({
  targets,
  allTargets,
  projects,
  projectCountByTarget,
  notice,
  onDismissNotice,
  onSelectTarget,
  onAddTarget,
}: TargetsOverviewPaneProps) {
  const stats = useMemo(() => {
    const online = allTargets.filter((t) => t.status === "online").length
    const waiting = allTargets.filter((t) => t.status === "waiting").length
    const offline = allTargets.filter((t) => t.status === "offline").length
    const localCount = allTargets.filter((t) => t.mode === "local").length
    const agentCount = allTargets.length - localCount
    return {
      online,
      waiting,
      offline,
      localCount,
      agentCount,
      projectCount: projects.length,
    }
  }, [allTargets, projects])

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden">
      <div className="flex shrink-0 items-center justify-between border-b border-border px-6 py-4">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">
            Targets overview
          </h1>
          <p className="mt-0.5 text-sm text-muted-foreground">
            {stats.localCount} built-in local, {stats.agentCount} remote HTTP
            long-polling {stats.agentCount === 1 ? "agent" : "agents"}. Select a
            target to inspect runtime details or rotate credentials.
          </p>
        </div>
        <Button size="default" onClick={onAddTarget}>
          <Plus className="size-4" />
          Add target
        </Button>
      </div>

      {notice ? (
        <div
          role="status"
          className="flex shrink-0 items-center justify-between gap-3 border-b border-teal-600/20 bg-teal-600/10 px-6 py-2.5 text-sm text-teal-800 dark:text-teal-200"
        >
          <div className="flex items-center gap-2">
            <Check className="size-4 shrink-0" />
            <span>{notice}</span>
          </div>
          <button
            type="button"
            onClick={onDismissNotice}
            className="text-xs underline underline-offset-2 opacity-80 hover:opacity-100"
          >
            Dismiss
          </button>
        </div>
      ) : null}

      <div className="grid shrink-0 grid-cols-2 border-b border-border bg-muted/15 sm:grid-cols-4 sm:divide-x sm:divide-border">
        <div className="px-6 py-4">
          <div className="text-sm text-muted-foreground">Online</div>
          <div className="mt-1 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-teal-700 dark:text-teal-300">
              {stats.online}
            </span>
            <span className="text-xs text-muted-foreground">ready</span>
          </div>
        </div>
        <div className="px-6 py-4">
          <div className="text-sm text-muted-foreground">Waiting</div>
          <div className="mt-1 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-sky-700 dark:text-sky-300">
              {stats.waiting}
            </span>
            <span className="text-xs text-muted-foreground">first poll</span>
          </div>
        </div>
        <div className="px-6 py-4">
          <div className="text-sm text-muted-foreground">Offline</div>
          <div className="mt-1 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-destructive">
              {stats.offline}
            </span>
            <span className="text-xs text-muted-foreground">disconnected</span>
          </div>
        </div>
        <div className="px-6 py-4">
          <div className="text-sm text-muted-foreground">Assigned projects</div>
          <div className="mt-1 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-foreground">
              {stats.projectCount}
            </span>
            <span className="text-xs text-muted-foreground">
              across {allTargets.length} nodes
            </span>
          </div>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {targets.length === 0 ? (
          <div className="flex h-full flex-col items-center justify-center px-6 py-16 text-center">
            <p className="text-sm font-medium text-foreground">
              No targets match current filters
            </p>
            <p className="mt-1 text-sm text-muted-foreground">
              Adjust your search or status filter, or register a new remote
              agent target.
            </p>
          </div>
        ) : (
          <div>
            <div className="sticky top-0 z-10 grid grid-cols-[minmax(0,1.7fr)_minmax(0,1.6fr)_minmax(0,0.9fr)_minmax(0,1fr)_auto] items-center gap-4 border-b border-border bg-muted/35 px-6 py-2.5 text-xs font-medium text-muted-foreground backdrop-blur-xs">
              <span>Target</span>
              <span>Runtime</span>
              <span>Projects</span>
              <span>Last heartbeat</span>
              <span className="text-right">Status</span>
            </div>

            <ul className="divide-y divide-border">
              {targets.map((target) => {
                const RuntimeIcon =
                  target.target_type === "docker_compose" ? Container : Boxes
                const count = projectCountByTarget.get(target.id) ?? 0

                return (
                  <li key={target.id}>
                    <button
                      type="button"
                      onClick={() => onSelectTarget(target.id)}
                      className="group grid w-full grid-cols-[minmax(0,1.7fr)_minmax(0,1.6fr)_minmax(0,0.9fr)_minmax(0,1fr)_auto] items-center gap-4 px-6 py-3.5 text-left transition-colors hover:bg-muted/30"
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <span className="truncate font-mono text-sm font-medium text-foreground group-hover:underline">
                            {target.name}
                          </span>
                          <span className="rounded bg-muted px-1.5 py-0.5 text-xs font-medium text-muted-foreground">
                            {target.mode}
                          </span>
                        </div>
                        <div className="mt-0.5 truncate font-mono text-xs text-muted-foreground">
                          {target.agent_info.hostname || "Not reported yet"}
                        </div>
                      </div>

                      <div className="flex min-w-0 items-center gap-2 text-sm">
                        <RuntimeIcon className="size-4 shrink-0 text-muted-foreground" />
                        <div className="min-w-0">
                          <div className="text-foreground">
                            {target.target_type === "docker_compose"
                              ? "Docker Compose"
                              : "Kubernetes"}
                          </div>
                          <div className="truncate font-mono text-xs text-muted-foreground">
                            {target.agent_info.runtime_version || "—"}
                          </div>
                        </div>
                      </div>

                      <div className="font-mono text-sm text-foreground">
                        {count}
                      </div>

                      <div className="text-sm text-muted-foreground">
                        {target.mode === "local"
                          ? "Built-in"
                          : formatLastSeen(target.last_seen_at)}
                      </div>

                      <div className="flex items-center justify-end gap-3">
                        <TargetStatusBadge status={target.status} />
                        <ChevronRight className="size-4 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
                      </div>
                    </button>
                  </li>
                )
              })}
            </ul>
          </div>
        )}
      </div>
    </div>
  )
}

interface TargetDetailPaneProps {
  target: TargetRecord
  attachedProjects: TargetProjectRef[]
  existingNames: string[]
  notice: string | null
  onBackToOverview: () => void
  onDismissNotice: () => void
  onRename: (nextName: string) => void
  onOpenResetToken: () => void
  onOpenDelete: () => void
}

const TARGET_NAME_RE = /^[a-z0-9][a-z0-9-]{0,47}[a-z0-9]$|^[a-z0-9]$/

function TargetDetailPane({
  target,
  attachedProjects,
  existingNames,
  notice,
  onBackToOverview,
  onDismissNotice,
  onRename,
  onOpenResetToken,
  onOpenDelete,
}: TargetDetailPaneProps) {
  const [nameInput, setNameInput] = useState(target.name)
  const [renameError, setRenameError] = useState<string | null>(null)

  const RuntimeIcon =
    target.target_type === "docker_compose" ? Container : Boxes
  const isLocal = target.mode === "local"
  const canDelete = !isLocal && attachedProjects.length === 0

  function handleRenameSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setRenameError(null)
    const slug = nameInput.trim().toLowerCase()
    if (slug === target.name) return
    if (!TARGET_NAME_RE.test(slug)) {
      setRenameError("Use lowercase letters, numbers, and hyphens only.")
      return
    }
    if (existingNames.includes(slug)) {
      setRenameError(`Target "${slug}" already exists.`)
      return
    }
    onRename(slug)
  }

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden">
      {/* Compact Header */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-border px-6 py-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <button
              type="button"
              onClick={onBackToOverview}
              className="inline-flex items-center gap-1.5 text-sm font-medium text-muted-foreground hover:text-foreground"
            >
              <ArrowLeft className="size-4" />
              Overview
            </button>
            <span className="text-sm text-muted-foreground/50">/</span>
            <h1 className="font-mono text-lg font-semibold tracking-tight">
              {target.name}
            </h1>
            <TargetStatusBadge status={target.status} />
            <span className="inline-flex items-center gap-1.5 rounded border border-border bg-muted/40 px-2 py-0.5 text-xs text-muted-foreground">
              <RuntimeIcon className="size-3.5" />
              {target.target_type === "docker_compose"
                ? "Docker Compose"
                : "Kubernetes"}
            </span>
          </div>
          <p className="text-sm text-muted-foreground">
            {isLocal
              ? "Auto-detected built-in local executor (zero network overhead, protected from deletion)."
              : "External node connected via outbound HTTP/HTTPS long-polling agent (zero inbound ports)."}
          </p>
        </div>

        {!isLocal ? (
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={onOpenResetToken}
            >
              <KeyRound className="size-3.5" />
              Reset token
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!canDelete}
              onClick={onOpenDelete}
              title={
                canDelete
                  ? "Delete target"
                  : "Reassign attached projects before deleting"
              }
            >
              <Trash2 className="size-3.5" />
              Delete
            </Button>
          </div>
        ) : null}
      </div>

      {notice ? (
        <div
          role="status"
          className="flex shrink-0 items-center justify-between gap-3 border-b border-teal-600/20 bg-teal-600/10 px-6 py-2.5 text-sm text-teal-800 dark:text-teal-200"
        >
          <div className="flex items-center gap-2">
            <Check className="size-4 shrink-0" />
            <span>{notice}</span>
          </div>
          <button
            type="button"
            onClick={onDismissNotice}
            className="text-xs underline underline-offset-2 opacity-80 hover:opacity-100"
          >
            Dismiss
          </button>
        </div>
      ) : null}

      <div className="min-h-0 flex-1 overflow-y-auto p-6">
        <div className="max-w-4xl space-y-6">
          {target.status === "waiting" ? (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-sky-500/30 bg-sky-500/10 p-4">
              <div className="space-y-1">
                <div className="flex items-center gap-2 text-sm font-medium text-sky-900 dark:text-sky-200">
                  <Clock className="size-4" />
                  Waiting for first agent heartbeat
                </div>
                <p className="text-sm text-sky-800/80 dark:text-sky-200/80">
                  Start the <span className="font-mono">lane -agent</span>{" "}
                  process on the remote node using the one-time token. Lost the
                  command? Rotate the token to generate a new install snippet.
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={onOpenResetToken}
              >
                <KeyRound className="size-3.5" />
                Rotate & show command
              </Button>
            </div>
          ) : null}

          {target.status === "offline" ? (
            <div className="flex items-start gap-2.5 rounded-xl border border-destructive/30 bg-destructive/5 p-4 text-sm text-destructive">
              <AlertTriangle className="mt-0.5 size-4 shrink-0" />
              <div className="space-y-0.5">
                <div className="font-medium">Target is currently offline</div>
                <p className="text-destructive/85">
                  Last heartbeat was {formatLastSeen(target.last_seen_at)}. New
                  releases to this target are blocked until the agent resumes
                  polling.
                </p>
              </div>
            </div>
          ) : null}

          {/* Node Metadata */}
          <section className="overflow-hidden rounded-xl border border-border bg-card">
            <div className="flex items-center gap-2 border-b border-border bg-muted/35 px-4 py-2.5 text-sm font-medium text-foreground">
              <Cpu className="size-4 text-muted-foreground" />
              Node & runtime details
            </div>
            <dl className="grid divide-y divide-border sm:grid-cols-2 sm:divide-y-0">
              {[
                {
                  label: "Connection mode",
                  value: isLocal
                    ? "Built-in local (in-process)"
                    : "Outbound HTTP/HTTPS long-polling",
                },
                {
                  label: "Last heartbeat",
                  value: isLocal
                    ? "Always online (local)"
                    : formatLastSeen(target.last_seen_at),
                },
                {
                  label: "Runtime version",
                  value: target.agent_info.runtime_version || "—",
                  mono: true,
                },
                {
                  label: "Agent version",
                  value: target.agent_info.agent_version || "—",
                  mono: true,
                },
                {
                  label: "Hostname",
                  value: target.agent_info.hostname || "—",
                  mono: true,
                },
                {
                  label: "Platform",
                  value:
                    target.agent_info.os && target.agent_info.arch
                      ? `${target.agent_info.os}/${target.agent_info.arch}`
                      : "—",
                  mono: true,
                },
                {
                  label: "Work directory",
                  value: target.agent_info.work_dir || "—",
                  mono: true,
                },
                {
                  label: "Registered",
                  value: new Date(target.created_at).toLocaleDateString(),
                },
              ].map((item, idx) => (
                <div
                  key={item.label}
                  className={cn(
                    "px-4 py-3.5",
                    idx >= 2 && "sm:border-t sm:border-border",
                    idx % 2 === 1 && "sm:border-l sm:border-border",
                  )}
                >
                  <dt className="text-xs text-muted-foreground">
                    {item.label}
                  </dt>
                  <dd
                    className={cn(
                      "mt-1 text-sm text-foreground",
                      item.mono && "font-mono",
                    )}
                  >
                    {item.value}
                  </dd>
                </div>
              ))}
            </dl>
          </section>

          {/* Attached Projects */}
          <section className="overflow-hidden rounded-xl border border-border bg-card">
            <div className="flex items-center justify-between border-b border-border bg-muted/35 px-4 py-2.5 text-sm font-medium text-foreground">
              <span>Assigned projects ({attachedProjects.length})</span>
            </div>

            {attachedProjects.length === 0 ? (
              <p className="px-4 py-6 text-center text-sm text-muted-foreground">
                No projects currently point to this target.
              </p>
            ) : (
              <ul className="divide-y divide-border">
                {attachedProjects.map((project) => {
                  const dotClass =
                    project.state === "running"
                      ? "bg-teal-600 dark:bg-teal-400"
                      : project.state === "stopped"
                        ? "bg-amber-500"
                        : "bg-muted-foreground/40"
                  return (
                    <li key={project.id}>
                      <Link
                        to={`/projects/${project.name}`}
                        className="group flex items-center justify-between gap-3 px-4 py-3 text-sm transition-colors hover:bg-muted/30"
                      >
                        <div className="flex min-w-0 items-center gap-2.5">
                          <span
                            className={cn(
                              "size-2 shrink-0 rounded-full",
                              dotClass,
                            )}
                          />
                          <span className="font-medium text-foreground group-hover:underline">
                            {project.display_name || project.name}
                          </span>
                          <span className="font-mono text-xs text-muted-foreground">
                            {project.name}
                          </span>
                          {target.target_type === "kubernetes" ? (
                            <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-muted-foreground">
                              ns/{project.k8s_namespace}
                            </span>
                          ) : null}
                        </div>
                        <ChevronRight className="size-4 text-muted-foreground/60 group-hover:text-foreground" />
                      </Link>
                    </li>
                  )
                })}
              </ul>
            )}
          </section>

          {/* Agent Target Management */}
          {!isLocal ? (
            <div className="grid gap-6 md:grid-cols-2">
              <form
                onSubmit={handleRenameSubmit}
                className="space-y-3 rounded-xl border border-border bg-card p-5"
              >
                <h2 className="text-sm font-semibold">Rename target</h2>
                <div className="space-y-1.5">
                  <Label htmlFor="rename-target-input">Target name</Label>
                  <Input
                    id="rename-target-input"
                    value={nameInput}
                    onChange={(e) => setNameInput(e.target.value)}
                    className="h-9 font-mono text-sm"
                  />
                </div>
                {renameError ? (
                  <p className="text-xs text-destructive">{renameError}</p>
                ) : null}
                <Button
                  type="submit"
                  size="sm"
                  disabled={nameInput.trim().toLowerCase() === target.name}
                >
                  Save name
                </Button>
              </form>

              <section className="space-y-3 rounded-xl border border-destructive/30 bg-destructive/5 p-5">
                <h2 className="text-sm font-semibold text-destructive">
                  Delete target
                </h2>
                <p className="text-sm leading-relaxed text-muted-foreground">
                  {canDelete
                    ? "Permanently removes this target from active selection and revokes its agent credentials."
                    : `Cannot delete while ${attachedProjects.length} ${
                        attachedProjects.length === 1 ? "project is" : "projects are"
                      } assigned (${attachedProjects
                        .map((p) => p.name)
                        .join(", ")}). Switch those projects to another target first.`}
                </p>
                <Button
                  type="button"
                  variant="destructive"
                  size="sm"
                  disabled={!canDelete}
                  onClick={onOpenDelete}
                >
                  Delete target
                </Button>
              </section>
            </div>
          ) : null}
        </div>
      </div>
    </div>
  )
}
