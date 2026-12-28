import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import {
  Ban,
  Check,
  Copy,
  ExternalLink,
  LoaderCircle,
  Pause,
  Play,
  RefreshCw,
  Terminal,
  Trash2,
  X,
} from "lucide-react"
import { cn } from "cn"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { copyToClipboard } from "@/lib/utils"
import { getProjectRuntimeApi } from "../api"
import { useProjectStore } from "../store-context"
import type {
  PortMapping,
  ProjectState,
  Release,
  ServiceRuntime,
  TargetType,
} from "../types"

const MAX_LOG_LINES = 2000
export const ALL_SERVICES = "__all__"

export type TerminalMode = "logs" | "deploy"

function serviceDotClass(svc: ServiceRuntime): string {
  if (svc.health === "unhealthy") return "bg-destructive"
  if (svc.state === "running") {
    if (svc.health === "starting") return "bg-amber-500"
    return "bg-teal-600 dark:bg-teal-400"
  }
  if (svc.state === "restarting" || svc.state === "pending") {
    return "bg-amber-500"
  }
  return "bg-muted-foreground/50"
}

function portLinkHref(publishedPort: number): string {
  const proto = publishedPort === 443 ? "https:" : window.location.protocol
  return `${proto}//${window.location.hostname}:${publishedPort}`
}

function formatDockerPort(p: PortMapping): string {
  const proto = p.protocol || "tcp"
  if (!p.published_port) {
    return `${p.target_port}/${proto}`
  }
  const host = p.host_ip
    ? p.host_ip.includes(":") && !p.host_ip.startsWith("[")
      ? `[${p.host_ip}]`
      : p.host_ip
    : ""
  const target = p.target_port ? `->${p.target_port}/${proto}` : `/${proto}`
  return `${host}:${p.published_port}${target}`
}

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
            : "Failed to inspect runtime services.",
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
    const poll = (signal?: AbortSignal) => {
      getProjectRuntimeApi(projectName, signal)
        .then((snap) => {
          setServices(snap.services)
          setActiveTargetName(snap.target_name ?? null)
          syncProjectRuntimeState(
            projectName,
            snap.state,
            snap.current_release_id,
          )
          setError(null)
        })
        .catch((err: unknown) => {
          if (err instanceof DOMException && err.name === "AbortError") return
          setError(
            err instanceof Error
              ? err.message
              : "Failed to inspect runtime services.",
          )
        })
        .finally(() => {
          if (!signal?.aborted) {
            setLoading(false)
          }
        })
    }
    poll(controller.signal)
    const timer = window.setInterval(() => poll(), 10_000)
    return () => {
      controller.abort()
      window.clearInterval(timer)
    }
  }, [projectName, projectState, syncProjectRuntimeState])

  return { services, activeTargetName, loading, error, refresh }
}

interface ServiceStatusStripProps {
  services: ServiceRuntime[]
  loading: boolean
  error: string | null
  targetType: TargetType
  projectState: ProjectState
  selectedService: string
  onSelectServiceLogs: (filterKey: string) => void
  onRefresh: () => void
}

export function ServiceStatusStrip({
  services,
  loading,
  error,
  targetType,
  projectState,
  selectedService,
  onSelectServiceLogs,
  onRefresh,
}: ServiceStatusStripProps) {
  const [copiedPortKey, setCopiedPortKey] = useState<string | null>(null)
  const copiedPortTimerRef = useRef<number | null>(null)

  useEffect(() => {
    return () => {
      if (copiedPortTimerRef.current !== null) {
        window.clearTimeout(copiedPortTimerRef.current)
      }
    }
  }, [])

  async function handleCopyPort(key: string, text: string) {
    if (!(await copyToClipboard(text))) return
    setCopiedPortKey(key)
    if (copiedPortTimerRef.current !== null) {
      window.clearTimeout(copiedPortTimerRef.current)
    }
    copiedPortTimerRef.current = window.setTimeout(() => {
      setCopiedPortKey(null)
      copiedPortTimerRef.current = null
    }, 1500)
  }

  if (projectState === "inactive" && services.length === 0 && !error) {
    return null
  }

  return (
    <section
      aria-label="Running services"
      className="shrink-0 border-b border-border bg-muted/15"
    >
      {error ? (
        <div className="flex items-center justify-between gap-3 px-5 py-2 text-xs text-destructive">
          <span>{error}</span>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={onRefresh}
            className="h-6 px-2 text-xs"
          >
            <RefreshCw className="size-3" />
            Retry
          </Button>
        </div>
      ) : loading && services.length === 0 ? (
        <div className="flex items-center justify-between gap-3 px-5 py-2 text-xs text-muted-foreground">
          <span>Inspecting runtime services...</span>
        </div>
      ) : services.length === 0 ? (
        <div className="flex items-center justify-between gap-3 px-5 py-2 text-xs text-muted-foreground">
          <span>No running containers or pods found.</span>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={onRefresh}
            className="h-6 px-2 text-xs"
          >
            <RefreshCw className="size-3" />
            Refresh
          </Button>
        </div>
      ) : (
        <ul className="max-h-36 divide-y divide-border/70 overflow-y-auto">
          {services.map((svc, idx) => {
            const filterKey =
              targetType === "kubernetes" ? svc.container_name : svc.name
            const isLogSelected = selectedService === filterKey
            return (
              <li
                key={`${svc.name}-${svc.container_name}`}
                className="flex flex-wrap items-center justify-between gap-2 px-5 py-2 text-xs"
              >
                <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
                  <div className="flex items-center gap-2">
                    <span
                      aria-label={svc.health || svc.state}
                      className={cn(
                        "size-2 shrink-0 rounded-full",
                        serviceDotClass(svc),
                      )}
                    />
                    <span className="font-mono text-sm font-medium text-foreground">
                      {svc.name}
                    </span>
                  </div>
                  <span className="text-muted-foreground">
                    {svc.status_text || svc.state}
                  </span>
                  {svc.image ? (
                    <span
                      title={svc.image}
                      className="max-w-xs truncate font-mono text-muted-foreground/85"
                    >
                      {svc.image}
                    </span>
                  ) : null}
                </div>

                <div className="flex flex-wrap items-center gap-1.5">
                  {svc.ports.map((p) => {
                    const label = formatDockerPort(p)
                    const portKey = `${svc.container_name}-${p.host_ip ?? ""}-${p.published_port ?? 0}-${p.target_port}-${p.protocol}`
                    const isCopied = copiedPortKey === portKey
                    const canOpenLink =
                      Boolean(p.published_port) && p.protocol !== "udp"
                    return (
                      <span
                        key={portKey}
                        className={cn(
                          "inline-flex items-center overflow-hidden rounded-md border font-mono text-xs",
                          p.published_port
                            ? "border-border bg-background text-foreground"
                            : "border-border/70 text-muted-foreground",
                        )}
                      >
                        <button
                          type="button"
                          onClick={() => void handleCopyPort(portKey, label)}
                          title={
                            isCopied
                              ? `Copied ${label}`
                              : `Click to copy ${label}`
                          }
                          className="inline-flex cursor-pointer items-center gap-1 px-2 py-0.5 transition-colors hover:bg-muted"
                        >
                          <span>{label}</span>
                          {isCopied ? (
                            <Check className="size-3 text-teal-600 dark:text-teal-400" />
                          ) : null}
                        </button>
                        {canOpenLink && p.published_port ? (
                          <a
                            href={portLinkHref(p.published_port)}
                            target="_blank"
                            rel="noreferrer"
                            aria-label={`Open ${portLinkHref(p.published_port)}`}
                            title={`Open ${portLinkHref(p.published_port)}`}
                            className="inline-flex items-center border-l border-border px-1.5 py-1 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
                          >
                            <ExternalLink className="size-3" />
                          </a>
                        ) : null}
                      </span>
                    )
                  })}

                  <Button
                    type="button"
                    variant={isLogSelected ? "secondary" : "ghost"}
                    size="sm"
                    onClick={() => onSelectServiceLogs(filterKey)}
                    className="h-6 px-2 text-xs"
                  >
                    <Terminal className="size-3" />
                    Logs
                  </Button>

                  {idx === 0 ? (
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label="Refresh runtime status"
                      title="Refresh runtime status"
                      onClick={onRefresh}
                      className="size-6 text-muted-foreground"
                    >
                      <RefreshCw className="size-3" />
                    </Button>
                  ) : null}
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}

interface WorkspaceTerminalProps {
  projectName: string
  projectState: ProjectState
  targetType: TargetType
  services: ServiceRuntime[]
  selectedService: string
  onSelectedServiceChange: (next: string) => void
  mode: TerminalMode
  onModeChange: (next: TerminalMode) => void
  deployment: Release | null
  onCancelDeploy: (deployId: number) => void
}

export function WorkspaceTerminal({
  projectName,
  projectState,
  targetType,
  services,
  selectedService,
  onSelectedServiceChange,
  mode,
  onModeChange,
  deployment,
  onCancelDeploy,
}: WorkspaceTerminalProps) {
  const [lines, setLines] = useState<string[]>([])
  const [paused, setPaused] = useState(false)
  const [streamError, setStreamError] = useState<string | null>(null)
  const [connected, setConnected] = useState(false)
  const [copied, setCopied] = useState(false)

  const logBoxRef = useRef<HTMLPreElement>(null)
  const deployBoxRef = useRef<HTMLPreElement>(null)
  const stickToBottomRef = useRef(true)

  const serviceOptions = useMemo(() => {
    const unique = new Map<string, string>()
    for (const s of services) {
      const key = targetType === "kubernetes" ? s.container_name : s.name
      if (key && !unique.has(key)) {
        unique.set(key, s.name === key ? key : `${s.name} (${key})`)
      }
    }
    return Array.from(unique.entries())
  }, [services, targetType])

  useEffect(() => {
    if (paused || projectState === "inactive") {
      return
    }
    const params = new URLSearchParams({ tail: "200" })
    if (selectedService !== ALL_SERVICES) {
      params.set("service", selectedService)
    }
    const url = `/api/v1/projects/${encodeURIComponent(projectName)}/logs/stream?${params.toString()}`
    const es = new EventSource(url, { withCredentials: true })

    es.addEventListener("ready", () => {
      setConnected(true)
      setStreamError(null)
      setLines([])
    })

    es.addEventListener("log", (ev) => {
      try {
        const data = JSON.parse((ev as MessageEvent<string>).data) as {
          line?: string
        }
        if (data.line === undefined) return
        setLines((prev) => {
          const next = [...prev, data.line!]
          return next.length > MAX_LOG_LINES
            ? next.slice(next.length - MAX_LOG_LINES)
            : next
        })
      } catch {
        // Ignore malformed SSE frames.
      }
    })

    es.addEventListener("error", (ev) => {
      const raw = (ev as MessageEvent<string>).data
      if (raw) {
        try {
          const parsed = JSON.parse(raw) as { message?: string }
          if (parsed.message) {
            setStreamError(parsed.message)
          }
        } catch {
          // Non-JSON transport error handled below.
        }
      }
    })

    es.onerror = () => {
      setConnected(false)
    }

    return () => {
      es.close()
      setConnected(false)
    }
  }, [projectName, projectState, selectedService, paused])

  const deployLogs = useMemo(() => {
    if (!deployment) return ""
    const parts: string[] = []
    for (const step of deployment.steps) {
      if (step.log_text) parts.push(step.log_text)
      if (step.error_message) parts.push(`[error] ${step.error_message}`)
    }
    return parts.join("\n")
  }, [deployment])

  useEffect(() => {
    const el = logBoxRef.current
    if (!el || !stickToBottomRef.current || mode !== "logs") return
    el.scrollTop = el.scrollHeight
  }, [lines, mode])

  useEffect(() => {
    const el = deployBoxRef.current
    if (!el || mode !== "deploy") return
    el.scrollTop = el.scrollHeight
  }, [deployLogs, mode])

  function handleLogScroll() {
    const el = logBoxRef.current
    if (!el) return
    const distFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight
    stickToBottomRef.current = distFromBottom < 40
  }

  async function handleCopy(text: string) {
    if (!text) return
    if (!(await copyToClipboard(text))) return
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }

  const isDeploying =
    deployment !== null &&
    (deployment.status === "pending" || deployment.status === "running")

  const selectedLabel =
    selectedService === ALL_SERVICES
      ? "All services"
      : (serviceOptions.find(([k]) => k === selectedService)?.[1] ??
        selectedService)

  return (
    <section
      aria-label="Terminal"
      className="flex h-full min-h-0 flex-col bg-zinc-950 text-zinc-100"
    >
      {/* Unified Terminal Toolbar */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-zinc-800 bg-zinc-900/90 px-3.5 py-1.5">
        <div className="flex flex-wrap items-center gap-2.5">
          <div
            role="group"
            aria-label="Terminal view"
            className="inline-flex items-center rounded-md border border-zinc-800 bg-zinc-950 p-0.5 text-xs"
          >
            <button
              type="button"
              aria-pressed={mode === "logs"}
              onClick={() => onModeChange("logs")}
              className={cn(
                "inline-flex items-center gap-1.5 rounded px-2 py-0.5 font-medium transition-colors",
                mode === "logs"
                  ? "bg-zinc-800 text-zinc-100"
                  : "text-zinc-400 hover:text-zinc-200",
              )}
            >
              <Terminal className="size-3" />
              Logs
            </button>
            <button
              type="button"
              aria-pressed={mode === "deploy"}
              onClick={() => onModeChange("deploy")}
              className={cn(
                "inline-flex items-center gap-1.5 rounded px-2 py-0.5 font-medium transition-colors",
                mode === "deploy"
                  ? "bg-zinc-800 text-zinc-100"
                  : "text-zinc-400 hover:text-zinc-200",
              )}
            >
              {isDeploying ? (
                <LoaderCircle className="size-3 animate-spin text-teal-400" />
              ) : deployment?.status === "failed" ? (
                <span className="size-1.5 rounded-full bg-red-400" />
              ) : deployment?.status === "succeeded" ? (
                <span className="size-1.5 rounded-full bg-teal-400" />
              ) : null}
              Deploy
            </button>
          </div>

          {mode === "logs" ? (
            <>
              <Select
                value={selectedService}
                onValueChange={(v) => {
                  if (v) onSelectedServiceChange(v)
                }}
              >
                <SelectTrigger
                  size="sm"
                  aria-label="Filter logs by service"
                  className="h-7 min-w-[130px] border-zinc-700 bg-zinc-900 font-mono text-xs text-zinc-100"
                >
                  <SelectValue>{selectedLabel}</SelectValue>
                </SelectTrigger>
                <SelectContent align="start">
                  <SelectGroup>
                    <SelectItem value={ALL_SERVICES}>All services</SelectItem>
                    {serviceOptions.map(([key, label]) => (
                      <SelectItem key={key} value={key}>
                        <span className="font-mono text-xs">{label}</span>
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>

              <span className="inline-flex items-center gap-1.5 text-xs text-zinc-400">
                <span
                  className={cn(
                    "size-1.5 rounded-full",
                    paused || projectState === "inactive"
                      ? "bg-zinc-500"
                      : connected
                        ? "bg-teal-400"
                        : "bg-amber-400",
                  )}
                />
                {projectState === "inactive"
                  ? "Inactive"
                  : paused
                    ? "Paused"
                    : connected
                      ? "Live"
                      : "Connecting..."}
              </span>
            </>
          ) : deployment ? (
            <span className="inline-flex items-center gap-1.5 text-xs">
              {isDeploying ? (
                <span className="text-zinc-300">Deploying…</span>
              ) : deployment.status === "succeeded" ? (
                <span className="inline-flex items-center gap-1 text-teal-300">
                  <Check className="size-3.5" />
                  Deployed
                </span>
              ) : deployment.status === "canceled" ? (
                <span className="text-zinc-400">Canceled</span>
              ) : (
                <span className="inline-flex items-center gap-1 text-red-300">
                  <X className="size-3.5" />
                  Failed
                </span>
              )}
            </span>
          ) : null}
        </div>

        <div className="flex items-center gap-1">
          {mode === "logs" ? (
            <>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={projectState === "inactive"}
                onClick={() => setPaused((p) => !p)}
                className="h-7 px-2 text-xs text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
              >
                {paused ? (
                  <>
                    <Play className="size-3" />
                    Resume
                  </>
                ) : (
                  <>
                    <Pause className="size-3" />
                    Pause
                  </>
                )}
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={lines.length === 0}
                onClick={() => setLines([])}
                className="h-7 px-2 text-xs text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
              >
                <Trash2 className="size-3" />
                Clear
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={lines.length === 0}
                onClick={() => void handleCopy(lines.join("\n"))}
                className="h-7 px-2 text-xs text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
              >
                {copied ? (
                  <>
                    <Check className="size-3" />
                    Copied
                  </>
                ) : (
                  <>
                    <Copy className="size-3" />
                    Copy
                  </>
                )}
              </Button>
            </>
          ) : (
            <>
              {isDeploying && deployment ? (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => onCancelDeploy(deployment.id)}
                  className="h-7 px-2 text-xs text-red-300 hover:bg-red-500/15 hover:text-red-200"
                >
                  <Ban className="size-3" />
                  Cancel
                </Button>
              ) : null}
              {deployment?.status === "succeeded" ? (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => onModeChange("logs")}
                  className="h-7 px-2 text-xs text-teal-300 hover:bg-zinc-800 hover:text-teal-200"
                >
                  Container logs
                </Button>
              ) : null}
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={!deployLogs}
                onClick={() => void handleCopy(deployLogs)}
                className="h-7 px-2 text-xs text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
              >
                {copied ? (
                  <>
                    <Check className="size-3" />
                    Copied
                  </>
                ) : (
                  <>
                    <Copy className="size-3" />
                    Copy
                  </>
                )}
              </Button>
            </>
          )}
        </div>
      </div>

      {/* Deploy Steps Strip when in Deploy mode */}
      {mode === "deploy" && deployment ? (
        <div className="flex shrink-0 flex-wrap items-center gap-1.5 border-b border-zinc-800/80 bg-zinc-900/40 px-4 py-2">
          {deployment.steps.map((step) => (
            <span
              key={step.step_order}
              className={cn(
                "inline-flex items-center gap-1 rounded px-2 py-0.5 font-mono text-[11px]",
                step.status === "succeeded" && "bg-teal-500/15 text-teal-300",
                step.status === "running" && "bg-zinc-800 text-zinc-100",
                step.status === "failed" && "bg-red-500/20 text-red-300",
                (step.status === "pending" ||
                  step.status === "skipped" ||
                  step.status === "canceled") &&
                  "text-zinc-500",
              )}
            >
              {step.status === "running" ? (
                <LoaderCircle className="size-3 animate-spin" />
              ) : step.status === "succeeded" ? (
                <Check className="size-3" />
              ) : step.status === "failed" ? (
                <X className="size-3" />
              ) : null}
              {step.step_key}
            </span>
          ))}
        </div>
      ) : null}

      {mode === "logs" && streamError ? (
        <div className="shrink-0 border-b border-destructive/40 bg-destructive/15 px-4 py-2 text-xs text-red-300">
          {streamError}
        </div>
      ) : null}

      {mode === "logs" ? (
        <pre
          ref={logBoxRef}
          onScroll={handleLogScroll}
          className="min-h-0 flex-1 overflow-auto p-4 font-mono text-xs leading-6 text-zinc-200 whitespace-pre-wrap break-words"
        >
          {projectState === "inactive"
            ? "Deploy this project to stream live container logs."
            : lines.length === 0
              ? "Waiting for log output..."
              : lines.join("\n")}
        </pre>
      ) : (
        <pre
          ref={deployBoxRef}
          className="min-h-0 flex-1 overflow-auto p-4 font-mono text-xs leading-6 text-zinc-200 whitespace-pre-wrap break-words"
        >
          {!deployment
            ? "No deployment output yet. Click Deploy or Update to run."
            : deployLogs ||
              deployment.error_message ||
              (isDeploying ? "Starting deployment..." : "No output recorded.")}
        </pre>
      )}
    </section>
  )
}
