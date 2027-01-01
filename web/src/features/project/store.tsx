import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react"
import {
  cancelReleaseApi,
  createProjectApi,
  createReleaseApi,
  createTargetApi,
  deleteProjectApi,
  deleteTargetApi,
  listProjectReleasesApi,
  listProjects,
  listRecentReleases,
  listTargets,
  renameTargetApi,
  getTargetTokenApi,
  resetTargetTokenApi,
  runProjectActionApi,
  updateProjectApi,
  type UpdateProjectPayload,
} from "./api"
import {
  ProjectStoreContext,
  type CreateProjectInput,
  type CreateTargetInput,
  type ProjectStoreValue,
} from "./store-context"
import { starterManifest } from "./templates"
import type {
  Project,
  ProjectState,
  Release,
  ReleaseStatus,
  StepStatus,
  TargetSummary,
} from "./types"

const MAX_STEP_LOG_CHARS = 2 * 1024 * 1024

interface StreamEventPayload {
  type: "step" | "log" | "done"
  release_id: number
  status?: ReleaseStatus
  step_order?: number
  step_key?: string
  step_status?: StepStatus
  log_line?: string
  error_message?: string
}

function mergeReleases(existing: Release[], incoming: Release[]): Release[] {
  const map = new Map<number, Release>()
  for (const r of existing) map.set(r.id, r)
  for (const r of incoming) {
    const current = map.get(r.id)
    if (current && (r.status === "pending" || r.status === "running")) {
      // A late summary must not erase the live stream or reopen a finished release.
      if (!r.steps.length || (current.status !== "running" && current.status !== "pending")) continue
    }
    map.set(r.id, r)
  }
  return Array.from(map.values()).sort(
    (a, b) =>
      new Date(b.created_at).getTime() - new Date(a.created_at).getTime(),
  )
}

export function ProjectStoreProvider({ children }: { children: ReactNode }) {
  const [targets, setTargets] = useState<TargetSummary[]>([])
  const [projects, setProjects] = useState<Project[]>([])
  const [releases, setReleases] = useState<Release[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const streamsRef = useRef<Map<number, EventSource>>(new Map())

  const refresh = useCallback(async (signal?: AbortSignal) => {
    try {
      const [nextTargets, nextProjects, nextReleases] = await Promise.all([
        listTargets(signal),
        listProjects(signal),
        listRecentReleases(30, signal),
      ])
      setTargets(nextTargets)
      setProjects(nextProjects)
      setReleases((prev) => mergeReleases(prev, nextReleases))
      setError(null)
    } catch (err) {
      if (err instanceof DOMException && err.name === "AbortError") return
      setError(
        err instanceof Error ? err.message : "Failed to load workspace data.",
      )
    } finally {
      setLoading(false)
    }
  }, [])

  const refreshTargets = useCallback(async () => {
    const nextTargets = await listTargets()
    setTargets(nextTargets)
  }, [])

  const syncProjectRuntimeState = useCallback(
    (
      projectName: string,
      state: ProjectState,
      currentReleaseId: number | null,
    ) => {
      setProjects((prev) => {
        let changed = false
        const next = prev.map((p) => {
          if (p.name !== projectName) return p
          if (p.state === state && p.current_release_id === currentReleaseId) {
            return p
          }
          changed = true
          return {
            ...p,
            state,
            current_release_id: currentReleaseId,
            current_target_id: currentReleaseId === null ? null : p.current_target_id,
          }
        })
        return changed ? next : prev
      })
    },
    [],
  )

  useEffect(() => {
    const controller = new AbortController()
    Promise.all([
      listTargets(controller.signal),
      listProjects(controller.signal),
      listRecentReleases(30, controller.signal),
    ])
      .then(([nextTargets, nextProjects, nextReleases]) => {
        setTargets(nextTargets)
        setProjects(nextProjects)
        setReleases((prev) => mergeReleases(prev, nextReleases))
        setError(null)
      })
      .catch((err: unknown) => {
        if (err instanceof DOMException && err.name === "AbortError") return
        setError(
          err instanceof Error ? err.message : "Failed to load workspace data.",
        )
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false)
        }
      })
    const activeStreams = streamsRef.current
    return () => {
      controller.abort()
      for (const es of activeStreams.values()) {
        es.close()
      }
      activeStreams.clear()
    }
  }, [])

  const subscribeRelease = useCallback(
    (releaseId: number) => {
      if (streamsRef.current.has(releaseId)) return
      const es = new EventSource(`/api/v1/releases/${releaseId}/stream`, {
        withCredentials: true,
      })
      streamsRef.current.set(releaseId, es)

      const closeStream = () => {
        es.close()
        streamsRef.current.delete(releaseId)
      }

      es.addEventListener("snapshot", (ev) => {
        try {
          const snap = JSON.parse((ev as MessageEvent<string>).data) as Release
          setReleases((prev) => mergeReleases(prev, [snap]))
          if (snap.status !== "pending" && snap.status !== "running") {
            closeStream()
            void refresh()
          }
        } catch {
          // Ignore malformed event payloads.
        }
      })

      es.addEventListener("step", (ev) => {
        try {
          const data = JSON.parse(
            (ev as MessageEvent<string>).data,
          ) as StreamEventPayload
          setReleases((prev) =>
            prev.map((r) => {
              if (r.id !== releaseId) return r
              return {
                ...r,
                status: data.status ?? r.status,
                steps: r.steps.map((s) =>
                  s.step_order === data.step_order && data.step_status
                    ? { ...s, status: data.step_status }
                    : s,
                ),
              }
            }),
          )
        } catch {
          // Ignore malformed event payloads.
        }
      })

      es.addEventListener("log", (ev) => {
        try {
          const data = JSON.parse(
            (ev as MessageEvent<string>).data,
          ) as StreamEventPayload
          if (!data.log_line) return
          setReleases((prev) =>
            prev.map((r) => {
              if (r.id !== releaseId) return r
              return {
                ...r,
                steps: r.steps.map((s) =>
                  s.step_order === data.step_order
                    ? {
                        ...s,
                        log_text: (s.log_text
                          ? `${s.log_text}\n${data.log_line}`
                          : data.log_line!).slice(-MAX_STEP_LOG_CHARS),
                      }
                    : s,
                ),
              }
            }),
          )
        } catch {
          // Ignore malformed event payloads.
        }
      })

      es.addEventListener("done", (ev) => {
        closeStream()
        try {
          const { status, error_message } = JSON.parse(
            (ev as MessageEvent<string>).data,
          ) as StreamEventPayload
          // A long-running release can fall outside the latest 30 returned by refresh.
          if (status) {
            setReleases((prev) =>
              prev.map((r) => r.id === releaseId
                ? { ...r, status, error_message: error_message ?? "", steps: [] }
                : r),
            )
          }
        } catch {
          // Refresh from storage if the event was malformed.
        }
        void refresh()
      })

      es.onerror = () => {
        closeStream()
        void refresh()
      }
    },
    [refresh],
  )

  const loadProjectReleases = useCallback(
    async (projectName: string) => {
      const items = await listProjectReleasesApi(projectName)
      setReleases((prev) => mergeReleases(prev, items))
      for (const rel of items) {
        if (rel.status === "pending" || rel.status === "running") {
          subscribeRelease(rel.id)
        }
      }
    },
    [subscribeRelease],
  )

  const getProjectByName = useCallback(
    (name: string) => projects.find((p) => p.name === name),
    [projects],
  )

  const getTargetById = useCallback(
    (id: number | null) =>
      id === null ? undefined : targets.find((t) => t.id === id),
    [targets],
  )

  const getProjectReleases = useCallback(
    (projectId: number) =>
      releases
        .filter((r) => r.project_id === projectId)
        .sort((a, b) => b.seq - a.seq),
    [releases],
  )

  const getCurrentRelease = useCallback(
    (project: Project) =>
      project.current_release_id === null
        ? undefined
        : releases.find((r) => r.id === project.current_release_id),
    [releases],
  )

  const createProject = useCallback(
    async (input: CreateProjectInput): Promise<Project> => {
      const created = await createProjectApi({
        display_name: input.display_name,
        description: input.description,
        target_type: input.target_type,
        target_id: input.target_id,
        k8s_namespace: input.k8s_namespace,
        manifest_yaml: input.use_starter_template
          ? starterManifest(input.target_type)
          : "",
      })
      setProjects((prev) => [created, ...prev])
      return created
    },
    [],
  )

  const updateProjectConfig = useCallback(
    async (
      projectName: string,
      patch: UpdateProjectPayload,
    ): Promise<Project> => {
      const updated = await updateProjectApi(projectName, patch)
      setProjects((prev) =>
        prev.map((p) => (p.id === updated.id ? updated : p)),
      )
      return updated
    },
    [],
  )

  const triggerRelease = useCallback(
    async (
      projectName: string,
      input: { version?: string; note?: string } = {},
    ): Promise<Release> => {
      const created = await createReleaseApi(projectName, input)
      setReleases((prev) => mergeReleases(prev, [created]))
      if (created.status === "pending" || created.status === "running") {
        subscribeRelease(created.id)
      } else {
        void refresh()
      }
      return created
    },
    [subscribeRelease, refresh],
  )

  const cancelRelease = useCallback(
    async (releaseId: number): Promise<void> => {
      await cancelReleaseApi(releaseId)
      void refresh()
    },
    [refresh],
  )

  const runRuntimeAction = useCallback(
    async (
      projectName: string,
      action: "start" | "restart" | "stop" | "down",
    ): Promise<Project> => {
      const updated = await runProjectActionApi(projectName, action)
      setProjects((prev) =>
        prev.map((p) => (p.id === updated.id ? updated : p)),
      )
      return updated
    },
    [],
  )

  const deleteProject = useCallback(async (projectName: string) => {
    await deleteProjectApi(projectName)
    setProjects((prev) => prev.filter((p) => p.name !== projectName))
  }, [])

  const createTarget = useCallback(
    async (
      input: CreateTargetInput,
    ): Promise<{ target: TargetSummary; token: string }> => {
      const res = await createTargetApi(input)
      setTargets((prev) => [...prev, res.target])
      return res
    },
    [],
  )

  const renameTarget = useCallback(
    async (targetId: number, name: string): Promise<TargetSummary> => {
      const updated = await renameTargetApi(targetId, name)
      setTargets((prev) =>
        prev.map((t) => (t.id === updated.id ? updated : t)),
      )
      return updated
    },
    [],
  )

  const getTargetToken = useCallback(
    (targetId: number): Promise<{ target: TargetSummary; token: string }> =>
      getTargetTokenApi(targetId),
    [],
  )

  const resetTargetToken = useCallback(
    async (
      targetId: number,
      serverUrl?: string,
    ): Promise<{ target: TargetSummary; token: string }> => {
      const res = await resetTargetTokenApi(targetId, serverUrl)
      setTargets((prev) =>
        prev.map((t) => (t.id === res.target.id ? res.target : t)),
      )
      return res
    },
    [],
  )

  const deleteTarget = useCallback(async (targetId: number) => {
    await deleteTargetApi(targetId)
    setTargets((prev) => prev.filter((t) => t.id !== targetId))
  }, [])

  const value = useMemo<ProjectStoreValue>(
    () => ({
      projects,
      targets,
      releases,
      loading,
      error,
      refresh: () => refresh(),
      refreshTargets,
      syncProjectRuntimeState,
      loadProjectReleases,
      getProjectByName,
      getTargetById,
      getProjectReleases,
      getCurrentRelease,
      createProject,
      updateProjectConfig,
      triggerRelease,
      cancelRelease,
      runRuntimeAction,
      deleteProject,
      createTarget,
      renameTarget,
      getTargetToken,
      resetTargetToken,
      deleteTarget,
    }),
    [
      projects,
      targets,
      releases,
      loading,
      error,
      refresh,
      refreshTargets,
      syncProjectRuntimeState,
      loadProjectReleases,
      getProjectByName,
      getTargetById,
      getProjectReleases,
      getCurrentRelease,
      createProject,
      updateProjectConfig,
      triggerRelease,
      cancelRelease,
      runRuntimeAction,
      deleteProject,
      createTarget,
      renameTarget,
      getTargetToken,
      resetTargetToken,
      deleteTarget,
    ],
  )

  return (
    <ProjectStoreContext.Provider value={value}>
      {children}
    </ProjectStoreContext.Provider>
  )
}
