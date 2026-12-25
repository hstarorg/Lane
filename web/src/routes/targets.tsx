import { useProjectStore } from "@/features/project/store-context"
import { TargetsView } from "@/features/target/components/targets-view"

export function TargetsRoute() {
  const {
    targets,
    projects,
    createTarget,
    renameTarget,
    resetTargetToken,
    deleteTarget,
  } = useProjectStore()

  return (
    <TargetsView
      targets={targets}
      projects={projects}
      onCreateTarget={createTarget}
      onRenameTarget={renameTarget}
      onResetToken={resetTargetToken}
      onDeleteTarget={deleteTarget}
    />
  )
}
