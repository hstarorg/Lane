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
