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
  KeyRound,
  MoreHorizontal,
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
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { formatLastSeen, generateSecretHex } from "../install"
import type {
  IssuedAgentToken,
  TargetProjectRef,
  TargetRecord,
  TargetType,
} from "../types"
import { CreateTargetDialog } from "./create-target-dialog"
import { TargetStatusBadge } from "./target-status-badge"
import { TokenDialog } from "./token-dialog"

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
        if (!q) return true
        return (
          t.name.toLowerCase().includes(q) ||
          t.agent_info.hostname.toLowerCase().includes(q) ||
          t.runtime_version.toLowerCase().includes(q)
        )
      })
  }, [targets, query])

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
        <div className="shrink-0 space-y-2.5 p-3">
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
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
          {sortedTargets.length === 0 ? (
            <div className="px-3 py-10 text-center text-sm text-muted-foreground">
              No matching targets.
            </div>
          ) : (
            <ul className="space-y-0.5">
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
                          : "text-foreground/90 hover:bg-background/60",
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
                        <span className="shrink-0 text-xs text-muted-foreground">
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
            allTargets={targets}
            projects={projects}
            notice={notice}
            onDismissNotice={() => setNotice(null)}
            onSelectTarget={(id) => setSelectedId(id)}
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
            <DialogTitle>
              Reset agent token for {selectedTarget?.name}?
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
  allTargets: TargetRecord[]
  projects: TargetProjectRef[]
  notice: string | null
  onDismissNotice: () => void
  onSelectTarget: (id: number) => void
}

function TargetsOverviewPane({
  allTargets,
  projects,
  notice,
  onDismissNotice,
  onSelectTarget,
}: TargetsOverviewPaneProps) {
  const stats = useMemo(() => {
    const online = allTargets.filter((t) => t.status === "online").length
    const waiting = allTargets.filter((t) => t.status === "waiting").length
    const offline = allTargets.filter((t) => t.status === "offline").length
    const localCount = allTargets.filter((t) => t.mode === "local").length
    const agentCount = allTargets.length - localCount
    const composeCount = allTargets.filter(
      (t) => t.target_type === "docker_compose",
    ).length
    const k8sCount = allTargets.length - composeCount
    return {
      online,
      waiting,
      offline,
      localCount,
      agentCount,
      composeCount,
      k8sCount,
      projectCount: projects.length,
    }
  }, [allTargets, projects])

  const needsAttention = useMemo(
    () => allTargets.filter((t) => t.status !== "online"),
    [allTargets],
  )

  return (
    <div className="h-full min-h-0 overflow-y-auto">
      <div className="mx-auto max-w-4xl space-y-10 px-8 py-8">
        <div className="space-y-1">
          <h1 className="text-xl font-semibold tracking-tight">
            Targets overview
          </h1>
          <p className="text-sm text-muted-foreground">
            Select a target on the left to inspect runtime metadata, assigned
            projects, or rotate agent credentials.
          </p>
        </div>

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
              onClick={onDismissNotice}
              className="text-xs underline underline-offset-2 opacity-80 hover:opacity-100"
            >
              Dismiss
            </button>
          </div>
        ) : null}

        <div className="grid grid-cols-2 gap-6 border-y border-border py-5 sm:grid-cols-4">
          <div>
            <div className="text-sm text-muted-foreground">Online</div>
            <div className="mt-1 font-mono text-2xl font-semibold text-teal-700 dark:text-teal-300">
              {stats.online}
            </div>
          </div>
          <div>
            <div className="text-sm text-muted-foreground">Waiting</div>
            <div className="mt-1 font-mono text-2xl font-semibold text-sky-700 dark:text-sky-300">
              {stats.waiting}
            </div>
          </div>
          <div>
            <div className="text-sm text-muted-foreground">Offline</div>
            <div className="mt-1 font-mono text-2xl font-semibold text-destructive">
              {stats.offline}
            </div>
          </div>
          <div>
            <div className="text-sm text-muted-foreground">
              Assigned projects
            </div>
            <div className="mt-1 font-mono text-2xl font-semibold text-foreground">
              {stats.projectCount}
            </div>
          </div>
        </div>

        {needsAttention.length > 0 ? (
          <section className="space-y-2.5">
            <h2 className="text-sm font-medium text-muted-foreground">
              Attention
            </h2>
            <ul className="divide-y divide-border border-y border-border">
              {needsAttention.map((target) => (
                <li key={target.id}>
                  <button
                    type="button"
                    onClick={() => onSelectTarget(target.id)}
                    className="group flex w-full items-center justify-between gap-3 py-3 text-left text-sm transition-colors"
                  >
                    <span className="flex items-center gap-2.5">
                      {target.status === "offline" ? (
                        <AlertTriangle className="size-4 shrink-0 text-destructive" />
                      ) : (
                        <Clock className="size-4 shrink-0 text-sky-500" />
                      )}
                      <span>
                        <span className="font-mono font-medium group-hover:underline">
                          {target.name}
                        </span>{" "}
                        <span className="text-muted-foreground">
                          {target.status === "offline"
                            ? `is offline (last heartbeat ${formatLastSeen(target.last_seen_at)})`
                            : "is waiting for its first agent heartbeat"}
                        </span>
                      </span>
                    </span>
                    <ChevronRight className="size-4 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
                  </button>
                </li>
              ))}
            </ul>
          </section>
        ) : null}

        <section className="space-y-2.5">
          <h2 className="text-sm font-medium text-muted-foreground">
            Fleet composition
          </h2>
          <dl className="grid grid-cols-2 gap-6 border-y border-border py-5 sm:grid-cols-4">
            <div>
              <dt className="text-xs text-muted-foreground">Built-in local</dt>
              <dd className="mt-1 font-mono text-lg font-medium text-foreground">
                {stats.localCount}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Remote agents</dt>
              <dd className="mt-1 font-mono text-lg font-medium text-foreground">
                {stats.agentCount}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Docker Compose</dt>
              <dd className="mt-1 font-mono text-lg font-medium text-foreground">
                {stats.composeCount}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Kubernetes</dt>
              <dd className="mt-1 font-mono text-lg font-medium text-foreground">
                {stats.k8sCount}
              </dd>
            </div>
          </dl>
        </section>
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
        <div className="flex flex-wrap items-center gap-2.5">
          <button
            type="button"
            onClick={onBackToOverview}
            className="inline-flex items-center gap-1.5 text-sm font-medium text-muted-foreground hover:text-foreground"
          >
            <ArrowLeft className="size-4" />
            Overview
          </button>
          <span className="text-sm text-muted-foreground/40">/</span>
          <h1 className="font-mono text-lg font-semibold tracking-tight">
            {target.name}
          </h1>
          <TargetStatusBadge status={target.status} />
          <span className="text-xs text-muted-foreground">
            {isLocal ? "Built-in local" : "Remote HTTP agent"}
          </span>
        </div>

        {!isLocal ? (
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  type="button"
                  variant="outline"
                  size="icon"
                  aria-label="Target actions"
                />
              }
            >
              <MoreHorizontal className="size-4" />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              <DropdownMenuItem onClick={onOpenResetToken}>
                <KeyRound className="size-4" />
                Reset token
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                variant="destructive"
                disabled={!canDelete}
                onClick={onOpenDelete}
              >
                <Trash2 className="size-4" />
                Delete target
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        ) : null}
      </div>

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
            onClick={onDismissNotice}
            className="text-xs underline underline-offset-2 opacity-80 hover:opacity-100"
          >
            Dismiss
          </button>
        </div>
      ) : null}

      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto max-w-4xl space-y-8 px-8 py-6">
          {target.status === "waiting" ? (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-sky-500/30 bg-sky-500/10 p-4">
              <div className="space-y-1">
                <div className="flex items-center gap-2 text-sm font-medium text-sky-900 dark:text-sky-200">
                  <Clock className="size-4" />
                  Waiting for first agent heartbeat
                </div>
                <p className="text-sm text-sky-800/80 dark:text-sky-200/80">
                  Run <span className="font-mono">lane -agent</span> on the
                  remote node with the one-time token. Lost it? Rotate to
                  generate a new install command.
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={onOpenResetToken}
              >
                <KeyRound className="size-3.5" />
                Rotate token
              </Button>
            </div>
          ) : null}

          {target.status === "offline" ? (
            <div className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-4 text-sm text-destructive">
              <AlertTriangle className="mt-0.5 size-4 shrink-0" />
              <span>
                Target offline since {formatLastSeen(target.last_seen_at)}. New
                releases are blocked until the agent resumes polling.
              </span>
            </div>
          ) : null}

          {/* Node Metadata — clean borderless grid */}
          <section className="space-y-3">
            <h2 className="text-sm font-medium text-muted-foreground">
              Runtime details
            </h2>
            <dl className="grid grid-cols-2 gap-x-8 gap-y-4 border-y border-border py-5 sm:grid-cols-4">
              {[
                {
                  label: "Orchestration",
                  value:
                    target.target_type === "docker_compose"
                      ? "Docker Compose"
                      : "Kubernetes",
                },
                {
                  label: "Last heartbeat",
                  value: isLocal
                    ? "Built-in local"
                    : formatLastSeen(target.last_seen_at),
                },
                {
                  label: "Runtime",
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
                  label: "Work dir",
                  value: target.agent_info.work_dir || "—",
                  mono: true,
                },
                {
                  label: "Registered",
                  value: new Date(target.created_at).toLocaleDateString(),
                },
              ].map((item) => (
                <div key={item.label} className="min-w-0">
                  <dt className="text-xs text-muted-foreground">
                    {item.label}
                  </dt>
                  <dd
                    className={cn(
                      "mt-1 truncate text-sm text-foreground",
                      item.mono && "font-mono",
                    )}
                    title={item.value}
                  >
                    {item.value}
                  </dd>
                </div>
              ))}
            </dl>
          </section>

          {/* Attached Projects */}
          <section className="space-y-2.5">
            <h2 className="text-sm font-medium text-muted-foreground">
              Assigned projects ({attachedProjects.length})
            </h2>
            {attachedProjects.length === 0 ? (
              <p className="border-t border-border py-5 text-sm text-muted-foreground">
                No projects currently point to this target.
              </p>
            ) : (
              <ul className="divide-y divide-border border-y border-border">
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
                        className="group flex items-center justify-between gap-3 py-3 text-sm"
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
                            <span className="font-mono text-xs text-muted-foreground">
                              ns/{project.k8s_namespace}
                            </span>
                          ) : null}
                        </div>
                        <ChevronRight className="size-4 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
                      </Link>
                    </li>
                  )
                })}
              </ul>
            )}
          </section>

          {/* Agent Target Management */}
          {!isLocal ? (
            <section className="space-y-6 border-t border-border pt-6">
              <form
                onSubmit={handleRenameSubmit}
                className="flex flex-wrap items-end gap-3"
              >
                <div className="min-w-[220px] flex-1 max-w-xs space-y-1.5">
                  <Label htmlFor="rename-target-input">Rename target</Label>
                  <Input
                    id="rename-target-input"
                    value={nameInput}
                    onChange={(e) => setNameInput(e.target.value)}
                    className="h-9 font-mono text-sm"
                  />
                </div>
                <Button
                  type="submit"
                  size="default"
                  variant="outline"
                  disabled={nameInput.trim().toLowerCase() === target.name}
                >
                  Save name
                </Button>
                {renameError ? (
                  <p className="w-full text-xs text-destructive">
                    {renameError}
                  </p>
                ) : null}
              </form>

              {!canDelete ? (
                <p className="text-xs text-muted-foreground">
                  To delete this target, reassign{" "}
                  <span className="font-mono text-foreground">
                    {attachedProjects.map((p) => p.name).join(", ")}
                  </span>{" "}
                  to another target first.
                </p>
              ) : null}
            </section>
          ) : null}
        </div>
      </div>
    </div>
  )
}
