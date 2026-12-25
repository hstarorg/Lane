import { useMemo, useState } from "react"
import { NavLink } from "react-router"
import { Boxes, Container, Plus, Search } from "lucide-react"
import { cn } from "cn"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { useProjectStore } from "../store-context"
import type { ProjectState } from "../types"

type StateFilter = "all" | ProjectState

const FILTERS: { value: StateFilter; label: string }[] = [
  { value: "all", label: "All" },
  { value: "running", label: "Running" },
  { value: "stopped", label: "Stopped" },
  { value: "inactive", label: "Inactive" },
]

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
  const [stateFilter, setStateFilter] = useState<StateFilter>("all")

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return projects.filter((p) => {
      if (stateFilter !== "all" && p.state !== stateFilter) return false
      if (!q) return true
      const target = getTargetById(p.target_id)
      return (
        p.name.toLowerCase().includes(q) ||
        p.display_name.toLowerCase().includes(q) ||
        (target?.name.toLowerCase().includes(q) ?? false)
      )
    })
  }, [projects, query, stateFilter, getTargetById])

  return (
    <aside
      aria-label="Projects sidebar"
      className={cn(
        "flex h-full shrink-0 flex-col border-r border-border bg-muted/20",
        className,
      )}
    >
      <div className="shrink-0 space-y-2.5 border-b border-border p-3">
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
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="search"
            placeholder="Search projects..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="h-8 bg-background pl-8 text-xs"
          />
        </div>

        <div
          role="tablist"
          aria-label="Filter projects"
          className="grid grid-cols-4 gap-0.5 rounded-lg border border-border bg-background p-0.5"
        >
          {FILTERS.map((item) => {
            const active = stateFilter === item.value
            return (
              <button
                key={item.value}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setStateFilter(item.value)}
                className={cn(
                  "rounded-md py-1 text-[11px] font-medium transition-colors",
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
        {filtered.length === 0 ? (
          <div className="px-3 py-10 text-center text-xs text-muted-foreground">
            {projects.length === 0
              ? "No projects yet."
              : "No matching projects."}
          </div>
        ) : (
          <ul className="space-y-1">
            {filtered.map((project) => {
              const target = getTargetById(project.target_id)
              const activeRelease = getCurrentRelease(project)
              const hasUnpublished =
                activeRelease !== undefined &&
                new Date(project.updated_at).getTime() >
                  new Date(activeRelease.created_at).getTime()
              const RuntimeIcon =
                project.target_type === "docker_compose" ? Container : Boxes

              const dotClass =
                project.state === "running"
                  ? "bg-teal-600 dark:bg-teal-400"
                  : project.state === "stopped"
                    ? "bg-amber-500 dark:bg-amber-400"
                    : "bg-muted-foreground/40"

              return (
                <li key={project.id}>
                  <NavLink
                    to={`/projects/${project.name}`}
                    className={({ isActive }) =>
                      cn(
                        "group relative flex flex-col gap-1 rounded-lg px-3 py-2.5 transition-colors",
                        isActive
                          ? "bg-background text-foreground shadow-xs ring-1 ring-border"
                          : "text-foreground/90 hover:bg-background/70",
                      )
                    }
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-2">
                        <span
                          aria-label={project.state}
                          className={cn("size-2 shrink-0 rounded-full", dotClass)}
                        />
                        <span className="truncate text-sm font-medium">
                          {project.display_name || project.name}
                        </span>
                      </div>
                      {hasUnpublished ? (
                        <span
                          title="Unpublished changes"
                          className="size-1.5 shrink-0 rounded-full bg-amber-500"
                        />
                      ) : null}
                    </div>

                    <div className="flex items-center justify-between gap-2 pl-4 text-[11px] text-muted-foreground">
                      <span className="flex min-w-0 items-center gap-1 font-mono">
                        <RuntimeIcon className="size-3 shrink-0" />
                        <span className="truncate">
                          {target?.name ?? `target-${project.target_id}`}
                          {project.target_type === "kubernetes"
                            ? `/${project.k8s_namespace}`
                            : ""}
                        </span>
                      </span>
                      <span className="shrink-0 font-mono">
                        {activeRelease ? `#${activeRelease.seq}` : "—"}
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
