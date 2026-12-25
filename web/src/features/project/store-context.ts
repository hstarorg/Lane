import { createContext, useContext } from "react"
import type { Project, Release, TargetSummary, TargetType } from "./types"

export interface CreateProjectInput {
  name: string
  display_name: string
  description: string
  target_type: TargetType
  target_id: number
  k8s_namespace: string
  use_starter_template: boolean
}

export interface CreateTargetInput {
  name: string
  target_type: TargetType
}

export interface ProjectStoreValue {
  projects: Project[]
  targets: TargetSummary[]
  releases: Release[]
  getProjectByName: (name: string) => Project | undefined
  getTargetById: (id: number) => TargetSummary | undefined
  getProjectReleases: (projectId: number) => Release[]
  getCurrentRelease: (project: Project) => Release | undefined
  createProject: (input: CreateProjectInput) => Project
  updateProjectConfig: (
    projectId: number,
    patch: Partial<
      Pick<
        Project,
        | "display_name"
        | "description"
        | "target_id"
        | "k8s_namespace"
        | "manifest_yaml"
        | "env_vars"
        | "secret_keys"
      >
    >,
  ) => void
  triggerRelease: (
    projectId: number,
    input: { version: string; note: string },
  ) => Release
  runRuntimeAction: (
    projectId: number,
    action: "restart" | "stop" | "down",
  ) => void
  deleteProject: (projectId: number) => void
  createTarget: (input: CreateTargetInput) => TargetSummary
  renameTarget: (targetId: number, name: string) => void
  resetTargetToken: (targetId: number) => void
  deleteTarget: (targetId: number) => void
}

export const ProjectStoreContext = createContext<ProjectStoreValue | null>(null)

export function useProjectStore(): ProjectStoreValue {
  const ctx = useContext(ProjectStoreContext)
  if (!ctx) {
    throw new Error("useProjectStore must be used inside ProjectStoreProvider")
  }
  return ctx
}
