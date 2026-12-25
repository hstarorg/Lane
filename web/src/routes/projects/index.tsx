import { useOutletContext } from "react-router"
import { ProjectsListView } from "@/features/project/components/projects-list"

interface ProjectsOutletContext {
  openCreateDialog: () => void
}

export function ProjectsIndexRoute() {
  const { openCreateDialog } = useOutletContext<ProjectsOutletContext>()
  return <ProjectsListView onCreateClick={openCreateDialog} />
}
