import { useCallback, useEffect, useState } from "react"
import { Button } from "@/components/ui/button"

interface SystemInfo {
  name: string
  version: string
}

async function getSystemInfo(signal?: AbortSignal): Promise<SystemInfo> {
  const res = await fetch("/api/v1/info", { signal })
  if (!res.ok) {
    throw new Error(`HTTP ${res.status}`)
  }
  return (await res.json()) as SystemInfo
}

export function IndexRoute() {
  const [info, setInfo] = useState<SystemInfo | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    const controller = new AbortController()
    getSystemInfo(controller.signal)
      .then((data) => {
        setInfo(data)
        setError(null)
      })
      .catch((err: unknown) => {
        if (err instanceof DOMException && err.name === "AbortError") {
          return
        }
        setError(err instanceof Error ? err.message : "Failed to reach API")
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false)
        }
      })
    return () => controller.abort()
  }, [])

  const handleRefresh = useCallback(() => {
    setLoading(true)
    setError(null)
    getSystemInfo()
      .then(setInfo)
      .catch((err: unknown) => {
        setError(err instanceof Error ? err.message : "Failed to reach API")
      })
      .finally(() => setLoading(false))
  }, [])

  return (
    <main className="mx-auto flex min-h-svh max-w-xl flex-col justify-center gap-4 px-6 py-12">
      <div className="space-y-1">
        <h1 className="text-2xl font-semibold tracking-tight">Lane</h1>
        <p className="text-sm text-muted-foreground">
          Application deployment and release management platform.
        </p>
      </div>

      <div className="rounded-lg border bg-card p-4 text-sm text-card-foreground">
        {loading ? (
          <p className="text-muted-foreground">Checking API status...</p>
        ) : error ? (
          <p className="text-destructive">API unreachable: {error}</p>
        ) : (
          <dl className="grid grid-cols-2 gap-2">
            <div>
              <dt className="text-xs text-muted-foreground">Service</dt>
              <dd className="font-mono">{info?.name}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Version</dt>
              <dd className="font-mono">{info?.version}</dd>
            </div>
          </dl>
        )}
      </div>

      <div>
        <Button variant="outline" size="sm" onClick={handleRefresh} disabled={loading}>
          Refresh status
        </Button>
      </div>
    </main>
  )
}
