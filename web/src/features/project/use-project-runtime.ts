import { useCallback, useEffect, useState } from "react"
import i18n from "@/i18n"
import { getProjectRuntimeApi } from "./api"
import { useProjectStore } from "./store-context"
import type { ProjectState, ServiceRuntime } from "./types"

export function useProjectRuntime(
  projectName: string,
  projectState: ProjectState,
) {
  const { syncProjectRuntimeState } = useProjectStore()
  const [services, setServices] = useState<ServiceRuntime[]>([])
  const [activeTargetName, setActiveTargetName] = useState<string | null>(null)
  const [loading, setLoading] = useState(projectState !== "inactive")
  const [error, setError] = useState<string | null>(null)

  const refresh = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const snap = await getProjectRuntimeApi(projectName, signal)
        setServices(snap.services)
        setActiveTargetName(snap.target_name ?? null)
        syncProjectRuntimeState(projectName, snap.state, snap.current_release_id)
        setError(null)
      } catch (err) {
        if (err instanceof DOMException && err.name === "AbortError") return
        setError(
          err instanceof Error
            ? err.message
            : i18n.t("projects.runtime.errInspect"),
        )
      } finally {
        if (!signal?.aborted) {
          setLoading(false)
        }
      }
    },
    [projectName, syncProjectRuntimeState],
  )

  useEffect(() => {
    const controller = new AbortController()
    const poll = () => void refresh(controller.signal)
    poll()
    const timer = window.setInterval(poll, 10_000)
    return () => {
      controller.abort()
      window.clearInterval(timer)
    }
  }, [refresh])

  return { services, activeTargetName, loading, error, refresh }
}
