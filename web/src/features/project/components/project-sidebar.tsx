import { useMemo, useState } from "react"
import { NavLink } from "react-router"
import { Boxes, Container, Plus, Search } from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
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
  const { t } = useTranslation()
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
      aria-label={t("projects.sidebarAria")}
      className={cn(
        "flex h-full shrink-0 flex-col border-r border-sidebar-border bg-sidebar",
        className,
      )}
    >
      <div className="shrink-0 space-y-2.5 p-3 pb-2.5">
        <div className="flex items-center justify-between gap-2 px-1">
          <div className="flex items-center gap-1.5">
            <span className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
              {t("projects.sidebarTitle")}
            </span>
            <span className="rounded-full bg-muted px-1.5 py-0.5 font-mono text-[10px] font-medium tabular-nums text-muted-foreground">
              {projects.length}
            </span>
          </div>
          <Button
            type="button"
            variant="outline"
            size="icon-sm"
            aria-label={t("projects.newProject")}
            title={t("projects.newProject")}
            onClick={onCreateClick}
            className="size-7 bg-background shadow-2xs"
          >
            <Plus className="size-3.5" />
          </Button>
        </div>

        <div className="relative">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="search"
            placeholder={t("projects.filterPlaceholder")}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="h-8 bg-background pl-8 text-xs shadow-2xs"
          />
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto px-2.5 pb-3">
        {filtered.length === 0 ? (
          <div className="px-3 py-10 text-center text-xs text-muted-foreground">
            {projects.length === 0
              ? t("projects.emptySidebar")
              : t("projects.noMatching")}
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
                        "group relative flex flex-col gap-1 rounded-lg border px-3 py-2 transition-colors",
                        isActive
                          ? "border-border bg-background text-foreground shadow-2xs before:absolute before:top-2 before:bottom-2 before:left-0 before:w-0.5 before:rounded-full before:bg-teal-600 dark:before:bg-teal-400"
                          : "border-transparent text-foreground/85 hover:bg-background/70 hover:text-foreground",
                      )
                    }
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-2">
                        <span
                          aria-label={t(`projects.state.${project.state}`)}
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
                          title={t("projects.modifiedTooltip")}
                          className="shrink-0 rounded bg-amber-500/15 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 dark:text-amber-300"
                        >
                          {t("projects.modified")}
                        </span>
                      ) : null}
                    </div>

                    <div className="flex items-center justify-between gap-2 pl-4 text-xs text-muted-foreground">
                      <span className="flex min-w-0 items-center gap-1.5 font-mono">
                        <RuntimeIcon className="size-3.5 shrink-0" />
                        <span className="truncate">
                          {project.target_id === null
                            ? t("projects.noTarget")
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
