import { useMemo } from "react"
import { Link } from "react-router"
import { Boxes, ChevronRight, Container, Plus } from "lucide-react"
import { cn } from "cn"
import { Button } from "@/components/ui/button"
import { formatRelativeTime } from "../format"
import { useProjectStore } from "../store-context"
import { ProjectStateBadge } from "./state-badge"

interface ProjectsListViewProps {
  onCreateClick: () => void
}

export function ProjectsListView({ onCreateClick }: ProjectsListViewProps) {
  const { projects, targets, getTargetById, getCurrentRelease } =
    useProjectStore()

  const summary = useMemo(() => {
    const running = projects.filter((p) => p.state === "running").length
    const stopped = projects.filter((p) => p.state === "stopped").length
    const inactive = projects.filter((p) => p.state === "inactive").length
    const targetsOnline = targets.filter((t) => t.is_online).length
    return {
      running,
      stopped,
      inactive,
      targetsOnline,
      targetsTotal: targets.length,
    }
  }, [projects, targets])

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden">
      <div className="flex shrink-0 items-center justify-between border-b border-border px-6 py-4">
        <div>
          <h1 className="text-lg font-semibold tracking-tight">Overview</h1>
          <p className="text-xs text-muted-foreground">
            Select a project from the left rail to edit manifests, manage
            secrets, or trigger a release.
          </p>
        </div>
        <Button size="sm" onClick={onCreateClick}>
          <Plus className="size-3.5" />
          New project
        </Button>
      </div>

      <div className="grid shrink-0 grid-cols-2 border-b border-border bg-muted/15 sm:grid-cols-4 sm:divide-x sm:divide-border">
        <div className="px-6 py-4">
          <div className="text-xs text-muted-foreground">Running</div>
          <div className="mt-1 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-teal-700 dark:text-teal-300">
              {summary.running}
            </span>
            <span className="text-xs text-muted-foreground">active</span>
          </div>
        </div>
        <div className="px-6 py-4">
          <div className="text-xs text-muted-foreground">Stopped</div>
          <div className="mt-1 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-amber-700 dark:text-amber-300">
              {summary.stopped}
            </span>
            <span className="text-xs text-muted-foreground">paused</span>
          </div>
        </div>
        <div className="px-6 py-4">
          <div className="text-xs text-muted-foreground">Inactive</div>
          <div className="mt-1 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-foreground">
              {summary.inactive}
            </span>
            <span className="text-xs text-muted-foreground">not deployed</span>
          </div>
        </div>
        <div className="px-6 py-4">
          <div className="text-xs text-muted-foreground">Targets online</div>
          <div className="mt-1 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-foreground">
              {summary.targetsOnline}
            </span>
            <span className="font-mono text-xs text-muted-foreground">
              / {summary.targetsTotal}
            </span>
          </div>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {projects.length === 0 ? (
          <div className="flex h-full flex-col items-center justify-center px-6 py-16 text-center">
            <p className="text-sm font-medium text-foreground">
              No projects configured
            </p>
            <p className="mt-1 max-w-sm text-sm text-muted-foreground">
              Create your first Docker Compose or Kubernetes project to edit its
              manifest and deploy.
            </p>
            <Button className="mt-4" size="sm" onClick={onCreateClick}>
              <Plus className="size-3.5" />
              Create project
            </Button>
          </div>
        ) : (
          <div>
            <div className="sticky top-0 z-10 grid grid-cols-[minmax(0,2.2fr)_minmax(0,1.4fr)_minmax(0,1.1fr)_auto] items-center gap-4 border-b border-border bg-muted/35 px-6 py-2.5 text-xs font-medium text-muted-foreground backdrop-blur-xs">
              <span>Project</span>
              <span>Target</span>
              <span>Active release</span>
              <span className="text-right">Status</span>
            </div>

            <ul className="divide-y divide-border">
              {projects.map((project) => {
                const target = getTargetById(project.target_id)
                const activeRelease = getCurrentRelease(project)
                const hasUnpublished =
                  activeRelease !== undefined &&
                  new Date(project.updated_at).getTime() >
                    new Date(activeRelease.created_at).getTime()
                const RuntimeIcon =
                  project.target_type === "docker_compose" ? Container : Boxes

                return (
                  <li key={project.id}>
                    <Link
                      to={`/projects/${project.name}`}
                      className="group grid grid-cols-[minmax(0,2.2fr)_minmax(0,1.4fr)_minmax(0,1.1fr)_auto] items-center gap-4 px-6 py-3.5 transition-colors hover:bg-muted/30"
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <span className="truncate text-sm font-medium text-foreground group-hover:underline">
                            {project.display_name || project.name}
                          </span>
                          <span className="font-mono text-xs text-muted-foreground">
                            {project.name}
                          </span>
                          {hasUnpublished ? (
                            <span className="rounded border border-amber-500/30 bg-amber-500/10 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 dark:text-amber-300">
                              Unpublished
                            </span>
                          ) : null}
                        </div>
                        {project.description ? (
                          <p className="mt-0.5 truncate text-xs text-muted-foreground">
                            {project.description}
                          </p>
                        ) : null}
                      </div>

                      <div className="flex items-center gap-2 text-xs">
                        <RuntimeIcon className="size-4 shrink-0 text-muted-foreground" />
                        <div className="min-w-0">
                          <div className="flex items-center gap-1.5">
                            <span className="truncate font-mono text-foreground">
                              {target?.name ?? `target-${project.target_id}`}
                            </span>
                            <span
                              className={cn(
                                "size-1.5 shrink-0 rounded-full",
                                target?.is_online
                                  ? "bg-teal-600 dark:bg-teal-400"
                                  : "bg-destructive",
                              )}
                            />
                          </div>
                          <div className="font-mono text-[11px] text-muted-foreground">
                            {project.target_type === "kubernetes"
                              ? `ns/${project.k8s_namespace}`
                              : "Docker Compose"}
                          </div>
                        </div>
                      </div>

                      <div className="text-xs">
                        {activeRelease ? (
                          <div className="flex items-center gap-1.5 font-mono text-foreground">
                            <span className="text-muted-foreground">
                              #{activeRelease.seq}
                            </span>
                            <span className="truncate">
                              {activeRelease.version}
                            </span>
                          </div>
                        ) : (
                          <span className="text-muted-foreground">
                            Not deployed
                          </span>
                        )}
                        <div className="mt-0.5 text-[11px] text-muted-foreground">
                          Updated {formatRelativeTime(project.updated_at)}
                        </div>
                      </div>

                      <div className="flex items-center justify-end gap-3">
                        <ProjectStateBadge state={project.state} />
                        <ChevronRight className="size-4 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
                      </div>
                    </Link>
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
