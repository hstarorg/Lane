import { apiFetch } from "@/lib/api"
import type {
  Project,
  ProjectState,
  Release,
  ServiceRuntime,
  TargetSummary,
  TargetType,
} from "./types"

export async function listTargets(
  signal?: AbortSignal,
): Promise<TargetSummary[]> {
  const res = await apiFetch<{ targets: TargetSummary[] }>("/api/v1/targets", {
    signal,
  })
  return res.targets
}

export function createTargetApi(input: {
  name: string
  target_type: TargetType
  server_url?: string
}): Promise<{ target: TargetSummary; token: string }> {
  return apiFetch<{ target: TargetSummary; token: string }>("/api/v1/targets", {
    method: "POST",
    body: JSON.stringify(input),
  })
}

export async function renameTargetApi(
  targetId: number,
  name: string,
): Promise<TargetSummary> {
  const res = await apiFetch<{ target: TargetSummary }>(
    `/api/v1/targets/${targetId}`,
    {
      method: "PATCH",
      body: JSON.stringify({ name }),
    },
  )
  return res.target
}

export function getTargetTokenApi(
  targetId: number,
): Promise<{ target: TargetSummary; token: string }> {
  return apiFetch<{ target: TargetSummary; token: string }>(
    `/api/v1/targets/${targetId}/token`,
  )
}

export function resetTargetTokenApi(
  targetId: number,
  serverUrl?: string,
): Promise<{ target: TargetSummary; token: string }> {
  return apiFetch<{ target: TargetSummary; token: string }>(
    `/api/v1/targets/${targetId}/reset-token`,
    {
      method: "POST",
      body: JSON.stringify({ server_url: serverUrl ?? "" }),
    },
  )
}

export function deleteTargetApi(targetId: number): Promise<void> {
  return apiFetch<void>(`/api/v1/targets/${targetId}`, {
    method: "DELETE",
  })
}

export async function listProjects(signal?: AbortSignal): Promise<Project[]> {
  const res = await apiFetch<{ projects: Project[] }>("/api/v1/projects", {
    signal,
  })
  return res.projects
}

export async function createProjectApi(input: {
  display_name: string
  description: string
  target_type: TargetType
  target_id: number | null
  k8s_namespace: string
  manifest_yaml: string
}): Promise<Project> {
  const res = await apiFetch<{ project: Project }>("/api/v1/projects", {
    method: "POST",
    body: JSON.stringify(input),
  })
  return res.project
}

export interface UpdateProjectPayload {
  display_name?: string
  description?: string
  target_id?: number
  k8s_namespace?: string
  manifest_yaml?: string
  env_vars?: Record<string, string>
  secrets_set?: Record<string, string>
  secrets_remove?: string[]
}

export async function updateProjectApi(
  name: string,
  patch: UpdateProjectPayload,
): Promise<Project> {
  const res = await apiFetch<{ project: Project }>(
    `/api/v1/projects/${encodeURIComponent(name)}`,
    {
      method: "PATCH",
      body: JSON.stringify(patch),
    },
  )
  return res.project
}

export async function runProjectActionApi(
  name: string,
  action: "start" | "restart" | "stop" | "down",
): Promise<Project> {
  const res = await apiFetch<{ project: Project }>(
    `/api/v1/projects/${encodeURIComponent(name)}/actions/${action}`,
    { method: "POST" },
  )
  return res.project
}

export function deleteProjectApi(name: string): Promise<void> {
  return apiFetch<void>(`/api/v1/projects/${encodeURIComponent(name)}`, {
    method: "DELETE",
  })
}

export async function listRecentReleases(
  limit = 30,
  signal?: AbortSignal,
): Promise<Release[]> {
  const res = await apiFetch<{ releases: Release[] }>(
    `/api/v1/releases?limit=${limit}`,
    { signal },
  )
  return res.releases
}

export async function listProjectReleasesApi(
  projectName: string,
  signal?: AbortSignal,
): Promise<Release[]> {
  const res = await apiFetch<{ releases: Release[] }>(
    `/api/v1/projects/${encodeURIComponent(projectName)}/releases?limit=50`,
    { signal },
  )
  return res.releases
}

export async function createReleaseApi(
  projectName: string,
  input: { version?: string; note?: string } = {},
): Promise<Release> {
  const res = await apiFetch<{ release: Release }>(
    `/api/v1/projects/${encodeURIComponent(projectName)}/releases`,
    {
      method: "POST",
      body: JSON.stringify({
        version: input.version ?? "",
        note: input.note ?? "",
      }),
    },
  )
  return res.release
}

export function cancelReleaseApi(releaseId: number): Promise<void> {
  return apiFetch<void>(`/api/v1/releases/${releaseId}/cancel`, {
    method: "POST",
  })
}

export interface RuntimeSnapshot {
  services: ServiceRuntime[]
  state: ProjectState
  target_name?: string
  current_release_id: number | null
}

export function getProjectRuntimeApi(
  projectName: string,
  signal?: AbortSignal,
): Promise<RuntimeSnapshot> {
  return apiFetch<RuntimeSnapshot>(
    `/api/v1/projects/${encodeURIComponent(projectName)}/runtime`,
    { signal },
  )
}

export async function getProjectSecretsApi(
  projectName: string,
  signal?: AbortSignal,
): Promise<Record<string, string>> {
  const res = await apiFetch<{ secrets: Record<string, string> }>(
    `/api/v1/projects/${encodeURIComponent(projectName)}/secrets`,
    { signal },
  )
  return res.secrets
}
