import { createContext, useContext } from "react"
import type { UpdateProjectPayload } from "./api"
import type {
  Project,
  ProjectState,
  Release,
  TargetSummary,
  TargetType,
} from "./types"

export interface CreateProjectInput {
  display_name: string
  description: string
  target_type: TargetType
  target_id: number | null
  k8s_namespace: string
  use_starter_template: boolean
}

export interface CreateTargetInput {
  name: string
  target_type: TargetType
  server_url?: string
}

export interface ProjectStoreValue {
  projects: Project[]
  targets: TargetSummary[]
  releases: Release[]
  loading: boolean
  error: string | null
  refresh: () => Promise<void>
  refreshTargets: () => Promise<void>
  syncProjectRuntimeState: (
    projectName: string,
    state: ProjectState,
    currentReleaseId: number | null,
  ) => void
  loadProjectReleases: (projectName: string) => Promise<void>
  getProjectByName: (name: string) => Project | undefined
  getTargetById: (id: number | null) => TargetSummary | undefined
  getProjectReleases: (projectId: number) => Release[]
  getCurrentRelease: (project: Project) => Release | undefined
  createProject: (input: CreateProjectInput) => Promise<Project>
  updateProjectConfig: (
    projectName: string,
    patch: UpdateProjectPayload,
  ) => Promise<Project>
  triggerRelease: (
    projectName: string,
    input?: { version?: string; note?: string },
  ) => Promise<Release>
  cancelRelease: (releaseId: number) => Promise<void>
  runRuntimeAction: (
    projectName: string,
    action: "start" | "restart" | "stop" | "down",
  ) => Promise<Project>
  deleteProject: (projectName: string) => Promise<void>
  createTarget: (
    input: CreateTargetInput,
  ) => Promise<{ target: TargetSummary; token: string }>
  renameTarget: (targetId: number, name: string) => Promise<TargetSummary>
  getTargetToken: (
    targetId: number,
  ) => Promise<{ target: TargetSummary; token: string }>
  resetTargetToken: (
    targetId: number,
    serverUrl?: string,
  ) => Promise<{ target: TargetSummary; token: string }>
  deleteTarget: (targetId: number) => Promise<void>
}

export const ProjectStoreContext = createContext<ProjectStoreValue | null>(null)

export function useProjectStore(): ProjectStoreValue {
  const ctx = useContext(ProjectStoreContext)
  if (!ctx) {
    throw new Error("useProjectStore must be used inside ProjectStoreProvider")
  }
  return ctx
}
