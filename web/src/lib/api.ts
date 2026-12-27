export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = "ApiError"
    this.status = status
    this.code = code
  }
}

interface ApiErrorPayload {
  code?: string
  message?: string
}

export async function apiFetch<T>(
  input: string,
  init: RequestInit = {},
): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body !== undefined && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json")
  }

  const res = await fetch(input, {
    ...init,
    credentials: "same-origin",
    headers,
  })

  if (!res.ok) {
    let code = "request_failed"
    let message = `Request failed (${res.status})`
    try {
      const payload = (await res.json()) as ApiErrorPayload
      if (payload.code) code = payload.code
      if (payload.message) message = payload.message
    } catch {
      // Keep status-based fallback when response is not JSON.
    }
    throw new ApiError(res.status, code, message)
  }

  if (res.status === 204) {
    return undefined as T
  }
  return (await res.json()) as T
}
