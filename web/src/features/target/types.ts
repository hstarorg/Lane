import i18n from "@/i18n"

export type TargetType = "docker_compose" | "kubernetes"
export type TargetMode = "local" | "agent"
export type TargetStatus = "online" | "waiting" | "offline"

export function targetStatusDotClass(status: TargetStatus): string {
  switch (status) {
    case "online":
      return "bg-teal-600 dark:bg-teal-400"
    case "waiting":
      return "bg-muted-foreground/50"
    case "offline":
      return "bg-destructive"
  }
}

export function targetStatusLabel(status: TargetStatus): string {
  switch (status) {
    case "online":
      return i18n.t("targets.status.online")
    case "waiting":
      return i18n.t("targets.status.waitingLong")
    case "offline":
      return i18n.t("targets.status.offline")
  }
}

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
  state: "inactive" | "running" | "unhealthy" | "stopped"
  target_id: number | null
  current_target_id: number | null
  k8s_namespace: string
}

export interface IssuedAgentToken {
  targetId: number
  targetName: string
  targetType: TargetType
  reason: "created" | "view" | "reset"
  token: string
}
