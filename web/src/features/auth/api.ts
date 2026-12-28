import { apiFetch } from "@/lib/api"

export interface AuthUser {
  id: number
  username: string
}

export interface AuthStatus {
  initialized: boolean
  authenticated: boolean
  user: AuthUser | null
}

export interface AuthResponse {
  user: AuthUser
}

export interface SystemInfo {
  name: string
  version: string
}

export interface SessionItem {
  id: number
  created_at: string
  last_seen_at: string
  expires_at: string
  is_current: boolean
  device: string
  device_type: "desktop" | "mobile" | "tablet" | "unknown" | string
  os: string
  browser: string
  ip: string
  location: string
}

export function getAuthStatus(signal?: AbortSignal): Promise<AuthStatus> {
  return apiFetch<AuthStatus>("/api/v1/auth/status", { signal })
}

export function getSystemInfo(signal?: AbortSignal): Promise<SystemInfo> {
  return apiFetch<SystemInfo>("/api/v1/info", { signal })
}

export function setupOwner(input: {
  username: string
  password: string
}): Promise<AuthResponse> {
  return apiFetch<AuthResponse>("/api/v1/auth/setup", {
    method: "POST",
    body: JSON.stringify(input),
  })
}

export function login(input: {
  username: string
  password: string
}): Promise<AuthResponse> {
  return apiFetch<AuthResponse>("/api/v1/auth/login", {
    method: "POST",
    body: JSON.stringify(input),
  })
}

export function logout(): Promise<void> {
  return apiFetch<void>("/api/v1/auth/logout", {
    method: "POST",
  })
}

export async function listSessions(signal?: AbortSignal): Promise<SessionItem[]> {
  const res = await apiFetch<{ sessions: SessionItem[] }>(
    "/api/v1/auth/sessions",
    { signal },
  )
  return res.sessions
}

export function revokeSession(id: number): Promise<void> {
  return apiFetch<void>(`/api/v1/auth/sessions/${id}`, {
    method: "DELETE",
  })
}

export function revokeOtherSessions(): Promise<{ revoked: number }> {
  return apiFetch<{ revoked: number }>("/api/v1/auth/sessions", {
    method: "DELETE",
  })
}

export function changePassword(input: {
  current_password: string
  new_password: string
}): Promise<void> {
  return apiFetch<void>("/api/v1/auth/password", {
    method: "POST",
    body: JSON.stringify(input),
  })
}
