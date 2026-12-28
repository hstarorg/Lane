import { useMemo, useState } from "react"
import { NavLink } from "react-router"
import { Boxes, Container, Plus, Search } from "lucide-react"
import { cn } from "cn"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { useProjectStore } from "../store-context"
import { hasUnappliedChanges } from "../types"

interface ProjectSidebarProps {
  onCreateClick: () => void
  className?: string
}

export function ProjectSidebar({
  onCreateClick,
  className,
}: ProjectSidebarProps) {
  const { projects, getTargetById, getCurrentRelease } = useProjectStore()
  const [query, setQuery] = useState("")

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return projects
    return projects.filter((p) => {
      const target = getTargetById(p.target_id)
      return (
        p.name.toLowerCase().includes(q) ||
        p.display_name.toLowerCase().includes(q) ||
        (target?.name.toLowerCase().includes(q) ?? false)
      )
    })
  }, [projects, query, getTargetById])

  return (
    <aside
      aria-label="Projects sidebar"
      className={cn(
        "flex h-full shrink-0 flex-col border-r border-border bg-muted/20",
        className,
      )}
    >
      <div className="shrink-0 space-y-2.5 p-3">
        <Button
          type="button"
          size="default"
          onClick={onCreateClick}
          className="w-full justify-center"
        >
          <Plus className="size-4" />
          New project
        </Button>

        <div className="relative">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="search"
            placeholder="Search projects..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="h-9 bg-background pl-8 text-sm"
          />
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto px-3 pb-3">
        {filtered.length === 0 ? (
          <div className="px-3 py-10 text-center text-sm text-muted-foreground">
            {projects.length === 0
              ? "No projects yet."
              : "No matching projects."}
          </div>
        ) : (
          <ul className="space-y-1">
            {filtered.map((project) => {
              const target = getTargetById(project.target_id)
              const activeRelease = getCurrentRelease(project)
              const isModified = hasUnappliedChanges(project, activeRelease)
              const RuntimeIcon =
                project.target_type === "docker_compose" ? Container : Boxes

              const dotClass =
                project.state === "running"
                  ? "bg-teal-600 dark:bg-teal-400"
                  : project.state === "unhealthy"
                    ? "bg-destructive"
                    : project.state === "stopped"
                      ? "bg-amber-500 dark:bg-amber-400"
                      : "bg-muted-foreground/40"

              return (
                <li key={project.id}>
                  <NavLink
                    to={`/projects/${project.name}`}
                    className={({ isActive }) =>
                      cn(
                        "group relative flex flex-col gap-1 rounded-lg border px-3 py-2.5 transition-colors",
                        isActive
                          ? "border-border bg-background text-foreground shadow-2xs"
                          : "border-transparent text-foreground/90 hover:bg-background/60",
                      )
                    }
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-2">
                        <span
                          aria-label={project.state}
                          className={cn(
                            "size-2 shrink-0 rounded-full",
                            dotClass,
                          )}
                        />
                        <span className="truncate text-sm font-medium">
                          {project.display_name || project.name}
                        </span>
                      </div>
                      {isModified ? (
                        <span
                          title="Saved configuration differs from running deployment"
                          className="shrink-0 rounded bg-amber-500/15 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 dark:text-amber-300"
                        >
                          Modified
                        </span>
                      ) : null}
                    </div>

                    <div className="flex items-center justify-between gap-2 pl-4 text-xs text-muted-foreground">
                      <span className="flex min-w-0 items-center gap-1.5 font-mono">
                        <RuntimeIcon className="size-3.5 shrink-0" />
                        <span className="truncate">
                          {project.target_id === null
                            ? "No target"
                            : (target?.name ?? `target-${project.target_id}`)}
                          {project.target_id !== null &&
                          project.target_type === "kubernetes"
                            ? `/${project.k8s_namespace}`
                            : ""}
                        </span>
                      </span>
                    </div>
                  </NavLink>
                </li>
              )
            })}
          </ul>
        )}
      </div>
    </aside>
  )
}
