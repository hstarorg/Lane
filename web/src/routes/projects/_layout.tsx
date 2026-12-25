import { useState } from "react"
import { Outlet, useParams } from "react-router"
import { cn } from "cn"
import { CreateProjectDialog } from "@/features/project/components/create-project-dialog"
import { ProjectSidebar } from "@/features/project/components/project-sidebar"

export function ProjectsLayoutRoute() {
  const { name } = useParams()
  const [createOpen, setCreateOpen] = useState(false)
  const hasSelectedProject = Boolean(name)

  return (
    <div className="flex h-full min-h-0 w-full overflow-hidden">
      <ProjectSidebar
        onCreateClick={() => setCreateOpen(true)}
        className={cn(
          "w-full lg:w-60 xl:w-64",
          hasSelectedProject ? "hidden lg:flex" : "flex",
        )}
      />

      <main
        className={cn(
          "min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background",
          hasSelectedProject ? "flex" : "hidden lg:flex",
        )}
      >
        <Outlet context={{ openCreateDialog: () => setCreateOpen(true) }} />
      </main>

      <CreateProjectDialog open={createOpen} onOpenChange={setCreateOpen} />
    </div>
  )
}
