import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import {
  Check,
  Copy,
  ExternalLink,
  Pause,
  Play,
  RefreshCw,
  Terminal,
  Trash2,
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
import type {
  PortMapping,
  ProjectState,
  ServiceRuntime,
  TargetType,
} from "../types"

const MAX_LOG_LINES = 2000
const ALL_SERVICES = "__all__"

interface RuntimePanelProps {
  projectName: string
  projectState: ProjectState
  targetType: TargetType
}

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

export function RuntimePanel({
  projectName,
  projectState,
  targetType,
}: RuntimePanelProps) {
  const [services, setServices] = useState<ServiceRuntime[]>([])
  const [loadingServices, setLoadingServices] = useState(true)
  const [servicesError, setServicesError] = useState<string | null>(null)
  const [selectedService, setSelectedService] = useState<string>(ALL_SERVICES)

  const [lines, setLines] = useState<string[]>([])
  const [paused, setPaused] = useState(false)
  const [streamError, setStreamError] = useState<string | null>(null)
  const [connected, setConnected] = useState(false)
  const [copied, setCopied] = useState(false)
  const [copiedPortKey, setCopiedPortKey] = useState<string | null>(null)

  const logBoxRef = useRef<HTMLPreElement>(null)
  const stickToBottomRef = useRef(true)
  const copiedPortTimerRef = useRef<number | null>(null)

  const fetchRuntime = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const items = await getProjectRuntimeApi(projectName, signal)
        setServices(items)
        setServicesError(null)
      } catch (err) {
        if (err instanceof DOMException && err.name === "AbortError") return
        setServicesError(
          err instanceof Error
            ? err.message
            : "Failed to inspect runtime services.",
        )
      } finally {
        if (!signal?.aborted) {
          setLoadingServices(false)
        }
      }
    },
    [projectName],
  )

  useEffect(() => {
    const controller = new AbortController()
    const run = (signal?: AbortSignal) => {
      getProjectRuntimeApi(projectName, signal)
        .then((items) => {
          setServices(items)
          setServicesError(null)
        })
        .catch((err: unknown) => {
          if (err instanceof DOMException && err.name === "AbortError") return
          setServicesError(
            err instanceof Error
              ? err.message
              : "Failed to inspect runtime services.",
          )
        })
        .finally(() => {
          if (!signal?.aborted) {
            setLoadingServices(false)
          }
        })
    }
    run(controller.signal)
    const timer = window.setInterval(() => run(), 10_000)
    return () => {
      controller.abort()
      window.clearInterval(timer)
    }
  }, [projectName, projectState])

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

  useEffect(() => {
    const el = logBoxRef.current
    if (!el || !stickToBottomRef.current) return
    el.scrollTop = el.scrollHeight
  }, [lines])

  function handleLogScroll() {
    const el = logBoxRef.current
    if (!el) return
    const distFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight
    stickToBottomRef.current = distFromBottom < 40
  }

  useEffect(() => {
    return () => {
      if (copiedPortTimerRef.current !== null) {
        window.clearTimeout(copiedPortTimerRef.current)
      }
    }
  }, [])

  async function handleCopyLogs() {
    if (lines.length === 0) return
    if (!(await copyToClipboard(lines.join("\n")))) return
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }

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

  const selectedLabel =
    selectedService === ALL_SERVICES
      ? "All services"
      : (serviceOptions.find(([k]) => k === selectedService)?.[1] ??
        selectedService)

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden">
      {/* Sub-services & Published Ports */}
      <section className="shrink-0 border-b border-border bg-background">
        <div className="flex items-center justify-between gap-3 px-6 py-2.5">
          <div className="flex items-center gap-2 text-sm font-medium text-foreground">
            <span>
              {targetType === "kubernetes" ? "Pods & ports" : "Services & ports"}
            </span>
            <span className="font-mono text-xs text-muted-foreground">
              ({services.length})
            </span>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => void fetchRuntime()}
          >
            <RefreshCw className="size-3.5" />
            Refresh
          </Button>
        </div>

        {servicesError ? (
          <div className="border-t border-border px-6 py-3 text-sm text-destructive">
            {servicesError}
          </div>
        ) : loadingServices ? (
          <div className="border-t border-border px-6 py-4 text-sm text-muted-foreground">
            Inspecting runtime services...
          </div>
        ) : services.length === 0 ? (
          <div className="border-t border-border px-6 py-4 text-sm text-muted-foreground">
            No containers or workloads found yet. Deploy this project to start
            services.
          </div>
        ) : (
          <ul className="max-h-56 divide-y divide-border overflow-y-auto border-t border-border">
            {services.map((svc) => {
              const filterKey =
                targetType === "kubernetes" ? svc.container_name : svc.name
              const isLogSelected = selectedService === filterKey
              return (
                <li
                  key={`${svc.name}-${svc.container_name}`}
                  className="flex flex-wrap items-center justify-between gap-3 px-6 py-2.5 text-sm"
                >
                  <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
                    <div className="flex items-center gap-2">
                      <span
                        aria-label={svc.health || svc.state}
                        className={cn(
                          "size-2 shrink-0 rounded-full",
                          serviceDotClass(svc),
                        )}
                      />
                      <span className="font-mono font-medium text-foreground">
                        {svc.name}
                      </span>
                    </div>
                    <span className="text-xs text-muted-foreground">
                      {svc.status_text || svc.state}
                    </span>
                    {svc.image ? (
                      <span
                        title={svc.image}
                        className="max-w-xs truncate font-mono text-xs text-muted-foreground"
                      >
                        {svc.image}
                      </span>
                    ) : null}
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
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
                              ? "border-border bg-muted/40 text-foreground"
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
                      onClick={() =>
                        setSelectedService(
                          isLogSelected ? ALL_SERVICES : filterKey,
                        )
                      }
                    >
                      <Terminal className="size-3.5" />
                      Logs
                    </Button>
                  </div>
                </li>
              )
            })}
          </ul>
        )}
      </section>

      {/* Live Service Logs Terminal */}
      <section className="flex min-h-0 flex-1 flex-col bg-zinc-950 text-zinc-100">
        <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-zinc-800 bg-zinc-900/90 px-4 py-2">
          <div className="flex flex-wrap items-center gap-3">
            <div className="flex items-center gap-2 text-sm text-zinc-200">
              <Terminal className="size-4 text-zinc-400" />
              <span className="font-medium">Live logs</span>
            </div>

            <Select
              value={selectedService}
              onValueChange={(v) => {
                if (v) setSelectedService(v)
              }}
            >
              <SelectTrigger
                size="sm"
                aria-label="Filter logs by service"
                className="min-w-[150px] border-zinc-700 bg-zinc-900 font-mono text-xs text-zinc-100"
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
                    ? "Streaming"
                    : "Connecting..."}
            </span>
          </div>

          <div className="flex items-center gap-1">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={projectState === "inactive"}
              onClick={() => setPaused((p) => !p)}
              className="text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
            >
              {paused ? (
                <>
                  <Play className="size-3.5" />
                  Resume
                </>
              ) : (
                <>
                  <Pause className="size-3.5" />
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
              className="text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
            >
              <Trash2 className="size-3.5" />
              Clear
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={lines.length === 0}
              onClick={handleCopyLogs}
              className="text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
            >
              {copied ? (
                <>
                  <Check className="size-3.5" />
                  Copied
                </>
              ) : (
                <>
                  <Copy className="size-3.5" />
                  Copy
                </>
              )}
            </Button>
          </div>
        </div>

        {streamError ? (
          <div className="border-b border-destructive/40 bg-destructive/15 px-4 py-2 text-xs text-red-300">
            {streamError}
          </div>
        ) : null}

        <pre
          ref={logBoxRef}
          onScroll={handleLogScroll}
          className="min-h-0 flex-1 overflow-auto p-4 font-mono text-sm leading-6 text-zinc-200 whitespace-pre-wrap"
        >
          {projectState === "inactive"
            ? "Deploy this project to stream live container logs."
            : lines.length === 0
              ? "Waiting for log output..."
              : lines.join("\n")}
        </pre>
      </section>
    </div>
  )
}
