import { useMemo } from "react"
import { Link } from "react-router"
import { AlertTriangle, ChevronRight, Clock, Plus } from "lucide-react"
import { Button } from "@/components/ui/button"
import { formatRelativeTime } from "../format"
import { useProjectStore } from "../store-context"
import { hasUnappliedChanges } from "../types"
import { ReleaseStatusBadge } from "./state-badge"

interface ProjectsListViewProps {
  onCreateClick: () => void
}

export function ProjectsListView({ onCreateClick }: ProjectsListViewProps) {
  const { projects, targets, releases, getCurrentRelease } = useProjectStore()

  const summary = useMemo(() => {
    const running = projects.filter((p) => p.state === "running").length
    const stopped = projects.filter((p) => p.state === "stopped").length
    const inactive = projects.filter((p) => p.state === "inactive").length
    const targetsOnline = targets.filter((t) => t.status === "online").length
    return {
      running,
      stopped,
      inactive,
      targetsOnline,
      targetsTotal: targets.length,
    }
  }, [projects, targets])

  const attentionItems = useMemo(() => {
    const items: {
      id: string
      kind: "warn" | "info"
      text: string
      to: string
    }[] = []

    for (const t of targets) {
      if (t.status === "offline") {
        items.push({
          id: `target-off-${t.id}`,
          kind: "warn",
          text: `Target ${t.name} is offline`,
          to: "/targets",
        })
      }
    }

    for (const p of projects) {
      if (p.state === "unhealthy") {
        items.push({
          id: `unhealthy-${p.id}`,
          kind: "warn",
          text: `${p.display_name || p.name} has unhealthy or restarting containers`,
          to: `/projects/${p.name}`,
        })
      }
      const active = getCurrentRelease(p)
      if (hasUnappliedChanges(p, active)) {
        items.push({
          id: `unpublished-${p.id}`,
          kind: "info",
          text: `${p.display_name || p.name} has unapplied configuration changes`,
          to: `/projects/${p.name}`,
        })
      }
    }
    return items
  }, [projects, targets, getCurrentRelease])

  const recentReleases = useMemo(() => {
    const projectById = new Map(projects.map((p) => [p.id, p]))
    return [...releases]
      .sort(
        (a, b) =>
          new Date(b.created_at).getTime() - new Date(a.created_at).getTime(),
      )
      .slice(0, 6)
      .map((release) => ({
        release,
        project: projectById.get(release.project_id),
      }))
      .filter((entry) => entry.project !== undefined)
  }, [projects, releases])

  return (
    <div className="h-full min-h-0 overflow-y-auto">
      <div className="mx-auto max-w-4xl space-y-10 px-8 py-8">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div className="space-y-1">
            <h1 className="text-xl font-semibold tracking-tight">Overview</h1>
            <p className="text-sm text-muted-foreground">
              Select a project on the left to edit its configuration or deploy.
            </p>
          </div>
          {projects.length === 0 ? (
            <Button onClick={onCreateClick}>
              <Plus className="size-4" />
              New project
            </Button>
          ) : null}
        </div>

        {/* Clean metric strip — no boxed cards */}
        <div className="grid grid-cols-2 gap-6 border-y border-border py-5 sm:grid-cols-4">
          <div>
            <div className="text-sm text-muted-foreground">Running</div>
            <div className="mt-1 font-mono text-2xl font-semibold text-teal-700 dark:text-teal-300">
              {summary.running}
            </div>
          </div>
          <div>
            <div className="text-sm text-muted-foreground">Stopped</div>
            <div className="mt-1 font-mono text-2xl font-semibold text-amber-700 dark:text-amber-300">
              {summary.stopped}
            </div>
          </div>
          <div>
            <div className="text-sm text-muted-foreground">Inactive</div>
            <div className="mt-1 font-mono text-2xl font-semibold text-foreground">
              {summary.inactive}
            </div>
          </div>
          <div>
            <div className="text-sm text-muted-foreground">Targets online</div>
            <div className="mt-1 flex items-baseline gap-1 font-mono text-2xl font-semibold text-foreground">
              <span>{summary.targetsOnline}</span>
              <span className="text-sm font-normal text-muted-foreground">
                / {summary.targetsTotal}
              </span>
            </div>
          </div>
        </div>

        {attentionItems.length > 0 ? (
          <section className="space-y-2.5">
            <h2 className="text-sm font-medium text-muted-foreground">
              Attention
            </h2>
            <ul className="divide-y divide-border border-y border-border">
              {attentionItems.map((item) => (
                <li key={item.id}>
                  <Link
                    to={item.to}
                    className="group flex items-center justify-between gap-3 py-3 text-sm transition-colors hover:text-foreground"
                  >
                    <span className="flex items-center gap-2.5">
                      {item.kind === "warn" ? (
                        <AlertTriangle className="size-4 shrink-0 text-destructive" />
                      ) : (
                        <Clock className="size-4 shrink-0 text-amber-500" />
                      )}
                      <span>{item.text}</span>
                    </span>
                    <ChevronRight className="size-4 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ) : null}

        <section className="space-y-2.5">
          <h2 className="text-sm font-medium text-muted-foreground">
            Recent deployments
          </h2>
          {recentReleases.length === 0 ? (
            <p className="border-t border-border py-6 text-sm text-muted-foreground">
              No deployments yet. Open a project to deploy your first stack.
            </p>
          ) : (
            <ul className="divide-y divide-border border-y border-border">
              {recentReleases.map(({ release, project }) => (
                <li key={release.id}>
                  <Link
                    to={`/projects/${project!.name}`}
                    className="group grid grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_auto_auto] items-center gap-4 py-3 text-sm transition-colors"
                  >
                    <div className="min-w-0">
                      <span className="font-medium text-foreground group-hover:underline">
                        {project!.display_name || project!.name}
                      </span>
                    </div>
                    <span className="truncate font-mono text-xs text-muted-foreground">
                      {release.target_name}
                    </span>
                    <ReleaseStatusBadge status={release.status} />
                    <span className="text-right text-xs text-muted-foreground">
                      {formatRelativeTime(release.created_at)}
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  )
}
