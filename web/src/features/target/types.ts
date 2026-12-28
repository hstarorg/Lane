export type TargetType = "docker_compose" | "kubernetes"
export type TargetMode = "local" | "agent"
export type TargetStatus = "online" | "waiting" | "offline"

export interface TargetAgentInfo {
  hostname: string
  os: string
  arch: string
  agent_version: string
  runtime_version: string
  work_dir: string
  protocol_version?: number
  supported_commands?: string[]
}

export interface TargetRecord {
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

export interface TargetProjectRef {
  id: number
  name: string
  display_name: string
  state: "inactive" | "running" | "stopped"
  target_id: number | null
  k8s_namespace: string
}

export interface IssuedAgentToken {
  targetId: number
  targetName: string
  targetType: TargetType
  reason: "created" | "view" | "reset"
  token: string
}
