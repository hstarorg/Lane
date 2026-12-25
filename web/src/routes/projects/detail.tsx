import { useParams } from "react-router"
import { LoaderCircle } from "lucide-react"
import {
  ProjectNotFound,
  ProjectWorkspace,
} from "@/features/project/components/project-workspace"
import { useProjectStore } from "@/features/project/store-context"

export function ProjectDetailRoute() {
  const { name = "" } = useParams()
  const { loading, getProjectByName } = useProjectStore()
  const project = getProjectByName(name)

  if (loading && !project) {
    return (
      <div className="flex h-full items-center justify-center gap-2 text-sm text-muted-foreground">
        <LoaderCircle className="size-4 animate-spin" />
        Loading project...
      </div>
    )
  }

  if (!project) {
    return <ProjectNotFound name={name} />
  }
  return <ProjectWorkspace key={project.id} project={project} />
}
