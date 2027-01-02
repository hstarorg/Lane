export type TargetType = "docker_compose" | "kubernetes"
export type TargetMode = "local" | "agent"
export type TargetStatus = "online" | "waiting" | "offline"
export type ProjectState = "inactive" | "running" | "unhealthy" | "stopped"
export type ReleaseStatus =
  | "pending"
  | "running"
  | "succeeded"
  | "failed"
  | "canceled"
export type StepStatus =
  | "pending"
  | "running"
  | "succeeded"
  | "failed"
  | "skipped"
  | "canceled"

export interface TargetAgentInfo {
  hostname: string
  os: string
  arch: string
  agent_version: string
  runtime_version: string
  work_dir: string
}

export interface TargetSummary {
  id: number
  name: string
  target_type: TargetType
  mode: TargetMode
  status: TargetStatus
  is_online: boolean
  runtime_version: string
  agent_info: TargetAgentInfo
  last_seen_at: string | null
  created_at: string
}

export interface ReleaseStep {
  id: number
  step_order: number
  step_key: "preflight" | "prepare" | "pull" | "apply" | "verify"
  step_name: string
  status: StepStatus
  error_message: string
  log_text: string
  duration_ms: number
}

export interface Release {
  id: number
  project_id: number
  target_id: number
  target_name: string
  seq: number
  version: string
  note: string
  status: ReleaseStatus
  snapshot_manifest: string
  snapshot_k8s_namespace: string
  snapshot_env_vars: Record<string, string>
  error_message: string
  created_at: string
  finished_at: string | null
  steps: ReleaseStep[]
}

export interface Project {
  id: number
  name: string
  display_name: string
  description: string
  target_type: TargetType
  target_id: number | null
  state: ProjectState
  manifest_yaml: string
  k8s_namespace: string
  env_vars: Record<string, string>
  secret_keys: string[]
  current_release_id: number | null
  current_target_id: number | null
  created_at: string
  updated_at: string
}

export interface PortMapping {
  host_ip?: string
  published_port?: number
  target_port: number
  protocol: string
}

export interface ServiceRuntime {
  name: string
  container_name: string
  image: string
  state: string
  health?: string
  status_text: string
  ports: PortMapping[]
}

export function formatTargetType(type: TargetType): string {
  return type === "docker_compose" ? "Docker Compose" : "Kubernetes"
}

export function manifestFileName(type: TargetType): string {
  return type === "docker_compose" ? "compose.yaml" : "manifest.yaml"
}

function sameEnvRecord(
  a: Record<string, string>,
  b: Record<string, string>,
): boolean {
  const keysA = Object.keys(a)
  const keysB = Object.keys(b)
  if (keysA.length !== keysB.length) return false
  return keysA.every((k) => Object.hasOwn(b, k) && a[k] === b[k])
}

export function hasUnappliedChanges(
  project: Project,
  active: Release | undefined,
): boolean {
  if (!active) return false
  if (project.manifest_yaml !== active.snapshot_manifest) return true
  if (project.target_id !== active.target_id) return true
  if (
    project.target_type === "kubernetes" &&
    (project.k8s_namespace || "default") !==
      (active.snapshot_k8s_namespace || "default")
  ) {
    return true
  }
  return !sameEnvRecord(project.env_vars, active.snapshot_env_vars)
}
