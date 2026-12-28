import { useProjectStore } from "@/features/project/store-context"
import { TargetsView } from "@/features/target/components/targets-view"

export function TargetsRoute() {
  const {
    targets,
    projects,
    refreshTargets,
    createTarget,
    renameTarget,
    getTargetToken,
    resetTargetToken,
    deleteTarget,
  } = useProjectStore()

  return (
    <TargetsView
      targets={targets}
      projects={projects}
      onRefreshTargets={refreshTargets}
      onCreateTarget={createTarget}
      onRenameTarget={renameTarget}
      onGetToken={getTargetToken}
      onResetToken={resetTargetToken}
      onDeleteTarget={deleteTarget}
    />
  )
}
