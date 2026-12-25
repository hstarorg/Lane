import { useParams } from "react-router"
import {
  ProjectNotFound,
  ProjectWorkspace,
} from "@/features/project/components/project-workspace"
import { useProjectStore } from "@/features/project/store-context"

export function ProjectDetailRoute() {
  const { name = "" } = useParams()
  const { getProjectByName } = useProjectStore()
  const project = getProjectByName(name)

  if (!project) {
    return <ProjectNotFound name={name} />
  }
  return <ProjectWorkspace key={project.id} project={project} />
}
