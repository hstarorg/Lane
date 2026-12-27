import { apiFetch } from "@/lib/api"

export interface RegistryItem {
  id: number
  server: string
  username: string
  has_password: boolean
  created_at: string
  updated_at: string
}

export async function listRegistries(
  signal?: AbortSignal,
): Promise<RegistryItem[]> {
  const res = await apiFetch<{ registries: RegistryItem[] }>(
    "/api/v1/registries",
    { signal },
  )
  return res.registries
}

export async function createRegistry(input: {
  server: string
  username: string
  password: string
}): Promise<RegistryItem> {
  const res = await apiFetch<{ registry: RegistryItem }>("/api/v1/registries", {
    method: "POST",
    body: JSON.stringify(input),
  })
  return res.registry
}

export async function updateRegistry(
  id: number,
  input: {
    server?: string
    username?: string
    password?: string
  },
): Promise<RegistryItem> {
  const res = await apiFetch<{ registry: RegistryItem }>(
    `/api/v1/registries/${id}`,
    {
      method: "PATCH",
      body: JSON.stringify(input),
    },
  )
  return res.registry
}

export function deleteRegistry(id: number): Promise<void> {
  return apiFetch<void>(`/api/v1/registries/${id}`, {
    method: "DELETE",
  })
}
