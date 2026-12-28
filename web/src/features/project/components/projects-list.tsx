import { useMemo } from "react"
import { Link } from "react-router"
import { AlertTriangle, ChevronRight, Clock, Plus } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { formatRelativeTime } from "../format"
import { useProjectStore } from "../store-context"
import { hasUnappliedChanges } from "../types"
import { ReleaseStatusBadge } from "./state-badge"

interface ProjectsListViewProps {
  onCreateClick: () => void
}

export function ProjectsListView({ onCreateClick }: ProjectsListViewProps) {
  const { t } = useTranslation()
  const { projects, targets, releases, getCurrentRelease } = useProjectStore()

  const summary = useMemo(() => {
    const running = projects.filter((p) => p.state === "running").length
    const stopped = projects.filter((p) => p.state === "stopped").length
    const inactive = projects.filter((p) => p.state === "inactive").length
    const targetsOnline = targets.filter((item) => item.status === "online").length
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

    for (const target of targets) {
      if (target.status === "offline") {
        items.push({
          id: `target-off-${target.id}`,
          kind: "warn",
          text: t("projects.overview.targetOffline", { name: target.name }),
          to: "/targets",
        })
      }
    }

    for (const p of projects) {
      const label = p.display_name || p.name
      if (p.state === "unhealthy") {
        items.push({
          id: `unhealthy-${p.id}`,
          kind: "warn",
          text: t("projects.overview.projectUnhealthy", { name: label }),
          to: `/projects/${p.name}`,
        })
      }
      const active = getCurrentRelease(p)
      if (hasUnappliedChanges(p, active)) {
        items.push({
          id: `unpublished-${p.id}`,
          kind: "info",
          text: t("projects.overview.projectUnapplied", { name: label }),
          to: `/projects/${p.name}`,
        })
      }
    }
    return items
  }, [projects, targets, getCurrentRelease, t])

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
    <div className="h-full min-h-0 overflow-y-auto bg-muted/35 dark:bg-sidebar/50">
      <div className="mx-auto max-w-4xl space-y-8 px-8 py-8">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div className="space-y-1">
            <h1 className="text-xl font-semibold tracking-tight">
              {t("projects.overview.title")}
            </h1>
            <p className="text-sm text-muted-foreground">
              {t("projects.overview.subtitle")}
            </p>
          </div>
          {projects.length === 0 ? (
            <Button onClick={onCreateClick}>
              <Plus className="size-4" />
              {t("projects.newProject")}
            </Button>
          ) : null}
        </div>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div className="rounded-xl border border-border/80 bg-card px-4 py-3.5 shadow-2xs">
            <div className="text-xs font-medium text-muted-foreground">
              {t("projects.overview.running")}
            </div>
            <div
              className={
                summary.running > 0
                  ? "mt-1.5 font-mono text-2xl font-semibold tabular-nums text-teal-700 dark:text-teal-300"
                  : "mt-1.5 font-mono text-2xl font-semibold tabular-nums text-muted-foreground/70"
              }
            >
              {summary.running}
            </div>
          </div>
          <div className="rounded-xl border border-border/80 bg-card px-4 py-3.5 shadow-2xs">
            <div className="text-xs font-medium text-muted-foreground">
              {t("projects.overview.stopped")}
            </div>
            <div
              className={
                summary.stopped > 0
                  ? "mt-1.5 font-mono text-2xl font-semibold tabular-nums text-amber-700 dark:text-amber-300"
                  : "mt-1.5 font-mono text-2xl font-semibold tabular-nums text-muted-foreground/70"
              }
            >
              {summary.stopped}
            </div>
          </div>
          <div className="rounded-xl border border-border/80 bg-card px-4 py-3.5 shadow-2xs">
            <div className="text-xs font-medium text-muted-foreground">
              {t("projects.overview.inactive")}
            </div>
            <div className="mt-1.5 font-mono text-2xl font-semibold tabular-nums text-foreground">
              {summary.inactive}
            </div>
          </div>
          <div className="rounded-xl border border-border/80 bg-card px-4 py-3.5 shadow-2xs">
            <div className="text-xs font-medium text-muted-foreground">
              {t("projects.overview.targetsOnline")}
            </div>
            <div className="mt-1.5 flex items-baseline gap-1 font-mono text-2xl font-semibold tabular-nums text-foreground">
              <span>{summary.targetsOnline}</span>
              <span className="text-sm font-normal text-muted-foreground">
                / {summary.targetsTotal}
              </span>
            </div>
          </div>
        </div>

        {attentionItems.length > 0 ? (
          <section className="space-y-2.5">
            <h2 className="text-xs font-semibold tracking-wider text-muted-foreground uppercase">
              {t("projects.overview.attention")}
            </h2>
            <ul className="divide-y divide-border overflow-hidden rounded-xl border border-border/80 bg-card shadow-2xs">
              {attentionItems.map((item) => (
                <li key={item.id}>
                  <Link
                    to={item.to}
                    className="group flex items-center justify-between gap-3 px-4 py-3 text-sm transition-colors hover:bg-muted/40"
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
          <h2 className="text-xs font-semibold tracking-wider text-muted-foreground uppercase">
            {t("projects.overview.recentDeployments")}
          </h2>
          {recentReleases.length === 0 ? (
            <div className="rounded-xl border border-border/80 bg-card px-5 py-7 text-sm text-muted-foreground shadow-2xs">
              {t("projects.overview.noDeployments")}
            </div>
          ) : (
            <ul className="divide-y divide-border overflow-hidden rounded-xl border border-border/80 bg-card shadow-2xs">
              {recentReleases.map(({ release, project }) => (
                <li key={release.id}>
                  <Link
                    to={`/projects/${project!.name}`}
                    className="group grid grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_6.25rem_4.5rem] items-center gap-4 px-4 py-3 text-sm transition-colors hover:bg-muted/40"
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
                    <span className="text-right text-xs tabular-nums text-muted-foreground">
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
