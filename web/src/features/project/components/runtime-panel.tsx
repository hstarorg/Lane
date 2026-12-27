import { memo, useCallback, useEffect, useMemo, useRef, useState } from "react"
import {
  Check,
  Copy,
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

const SERVICE_COLORS = [
  "text-cyan-400",
  "text-emerald-400",
  "text-violet-400",
  "text-amber-400",
  "text-sky-400",
  "text-pink-400",
]

const ANSI_FG: Record<number, string> = {
  30: "text-zinc-500",
  31: "text-red-400",
  32: "text-emerald-400",
  33: "text-amber-300",
  34: "text-blue-400",
  35: "text-fuchsia-400",
  36: "text-cyan-400",
  37: "text-zinc-200",
  90: "text-zinc-500",
  91: "text-red-300",
  92: "text-emerald-300",
  93: "text-amber-200",
  94: "text-sky-300",
  95: "text-fuchsia-300",
  96: "text-cyan-300",
  97: "text-white",
}

// eslint-disable-next-line no-control-regex
const ANSI_STRIP_RE = /\x1b\[[0-9;?]*[A-Za-z]/g
// eslint-disable-next-line no-control-regex
const ANSI_SGR_RE = /\x1b\[([0-9;]*)m/g
const COMPOSE_PREFIX_RE = /^([A-Za-z0-9][A-Za-z0-9._-]*)(\s*\|\s*)(.*)$/
const K8S_PREFIX_RE = /^(\[pod\/[^\]]+\])(\s+)(.*)$/
const TIMESTAMP_RE =
  /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?)(\s+)(.*)$/
const ERROR_LEVEL_RE =
  /(?:^|[\s[("=:])(FATAL|PANIC|ERROR|ERR|CRIT(?:ICAL)?)(?:$|[\s\])"=:,])/i
const WARN_LEVEL_RE = /(?:^|[\s[("=:])(WARN(?:ING)?)(?:$|[\s\])"=:,])/i
const DEBUG_LEVEL_RE = /(?:^|[\s[("=:])(DEBUG|TRACE)(?:$|[\s\])"=:,])/i
const INFO_TOKEN_RE = /(^|[\s[("=:])(INFO)(?=$|[\s\])"=:,])/i

function serviceColorClass(name: string): string {
  let hash = 0
  for (let i = 0; i < name.length; i++) {
    hash = (hash * 31 + name.charCodeAt(i)) | 0
  }
  return SERVICE_COLORS[Math.abs(hash) % SERVICE_COLORS.length]
}

interface AnsiSegment {
  text: string
  className: string
}

function parseAnsiSegments(input: string): AnsiSegment[] {
  const segments: AnsiSegment[] = []
  let fg = ""
  let bold = false
  let dim = false
  let lastIdx = 0

  ANSI_SGR_RE.lastIndex = 0
  let match: RegExpExecArray | null
  while ((match = ANSI_SGR_RE.exec(input)) !== null) {
    if (match.index > lastIdx) {
      const chunk = input.slice(lastIdx, match.index).replace(ANSI_STRIP_RE, "")
      if (chunk) {
        segments.push({
          text: chunk,
          className: cn(fg, bold && "font-semibold", dim && "opacity-65"),
        })
      }
    }
    const codes = (match[1] || "0").split(";").map((c) => Number.parseInt(c, 10))
    for (const code of codes) {
      if (Number.isNaN(code) || code === 0) {
        fg = ""
        bold = false
        dim = false
      } else if (code === 1) {
        bold = true
      } else if (code === 2) {
        dim = true
      } else if (code === 22) {
        bold = false
        dim = false
      } else if (code === 39) {
        fg = ""
      } else if (ANSI_FG[code]) {
        fg = ANSI_FG[code]
      }
    }
    lastIdx = ANSI_SGR_RE.lastIndex
  }
  if (lastIdx < input.length) {
    const tail = input.slice(lastIdx).replace(ANSI_STRIP_RE, "")
    if (tail) {
      segments.push({
        text: tail,
        className: cn(fg, bold && "font-semibold", dim && "opacity-65"),
      })
    }
  }
  return segments
}

const LogLine = memo(function LogLine({ line }: { line: string }) {
  let prefix = ""
  let sep = ""
  let rest = line

  const composeMatch = COMPOSE_PREFIX_RE.exec(rest)
  if (composeMatch) {
    prefix = composeMatch[1]
    sep = composeMatch[2]
    rest = composeMatch[3]
  } else {
    const k8sMatch = K8S_PREFIX_RE.exec(rest)
    if (k8sMatch) {
      prefix = k8sMatch[1]
      sep = k8sMatch[2]
      rest = k8sMatch[3]
    }
  }

  let timestamp = ""
  let tsSep = ""
  const tsMatch = TIMESTAMP_RE.exec(rest)
  if (tsMatch) {
    timestamp = tsMatch[1]
    tsSep = tsMatch[2]
    rest = tsMatch[3]
  }

  let body: React.ReactNode
  if (rest.includes("\x1b[")) {
    const segments = parseAnsiSegments(rest)
    body = segments.map((seg, idx) =>
      seg.className ? (
        <span key={idx} className={seg.className}>
          {seg.text}
        </span>
      ) : (
        seg.text
      ),
    )
  } else if (ERROR_LEVEL_RE.test(rest)) {
    body = <span className="text-red-400">{rest}</span>
  } else if (WARN_LEVEL_RE.test(rest)) {
    body = <span className="text-amber-300">{rest}</span>
  } else if (DEBUG_LEVEL_RE.test(rest)) {
    body = <span className="text-zinc-400">{rest}</span>
  } else {
    const infoMatch = INFO_TOKEN_RE.exec(rest)
    if (infoMatch) {
      const tokenStart = infoMatch.index + infoMatch[1].length
      const tokenEnd = tokenStart + infoMatch[2].length
      body = (
        <>
          {rest.slice(0, tokenStart)}
          <span className="text-emerald-400">{rest.slice(tokenStart, tokenEnd)}</span>
          {rest.slice(tokenEnd)}
        </>
      )
    } else {
      body = rest
    }
  }

  return (
    <div className="min-h-5">
      {prefix ? (
        <>
          <span className={cn("font-medium", serviceColorClass(prefix))}>
            {prefix}
          </span>
          <span className="text-zinc-600">{sep}</span>
        </>
      ) : null}
      {timestamp ? (
        <span className="text-zinc-500">
          {timestamp}
          {tsSep}
        </span>
      ) : null}
      {body}
    </div>
  )
})

interface RuntimePanelProps {
  projectName: string
  projectState: ProjectState
  targetType: TargetType
}

function serviceStatusMeta(svc: ServiceRuntime): {
  label: string
  badgeClass: string
  dotClass: string
} {
  if (svc.health === "unhealthy") {
    return {
      label: "Unhealthy",
      badgeClass:
        "border-destructive/30 bg-destructive/10 text-destructive",
      dotClass: "bg-destructive",
    }
  }
  if (svc.state === "running") {
    if (svc.health === "starting") {
      return {
        label: "Starting",
        badgeClass:
          "border-amber-500/25 bg-amber-500/10 text-amber-700 dark:border-amber-400/25 dark:bg-amber-400/10 dark:text-amber-300",
        dotClass: "bg-amber-500 dark:bg-amber-400",
      }
    }
    return {
      label: svc.health === "healthy" ? "Healthy" : "Running",
      badgeClass:
        "border-teal-600/20 bg-teal-600/10 text-teal-700 dark:border-teal-400/25 dark:bg-teal-400/10 dark:text-teal-300",
      dotClass: "bg-teal-600 dark:bg-teal-400",
    }
  }
  if (svc.state === "restarting" || svc.state === "pending") {
    return {
      label: svc.state === "restarting" ? "Restarting" : "Pending",
      badgeClass:
        "border-amber-500/25 bg-amber-500/10 text-amber-700 dark:border-amber-400/25 dark:bg-amber-400/10 dark:text-amber-300",
      dotClass: "bg-amber-500 dark:bg-amber-400",
    }
  }
  if (svc.state === "exited" || svc.state === "dead" || svc.state === "failed") {
    return {
      label: svc.state.charAt(0).toUpperCase() + svc.state.slice(1),
      badgeClass:
        "border-destructive/25 bg-destructive/8 text-destructive",
      dotClass: "bg-destructive",
    }
  }
  const raw = svc.state || "Unknown"
  return {
    label: raw.charAt(0).toUpperCase() + raw.slice(1),
    badgeClass: "border-border bg-muted/70 text-muted-foreground",
    dotClass: "bg-muted-foreground/60",
  }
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
    const plain = lines.map((l) => l.replace(ANSI_STRIP_RE, "")).join("\n")
    if (!(await copyToClipboard(plain))) return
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
    <div className="grid h-full min-h-0 grid-cols-1 grid-rows-[auto_minmax(0,1fr)] gap-4 overflow-hidden bg-muted/20 p-4 sm:p-5 lg:grid-cols-[260px_minmax(0,1fr)] lg:grid-rows-1 xl:grid-cols-[280px_minmax(0,1fr)]">
      {/* Left column: Containers / Pods cards */}
      <section className="flex min-h-0 flex-col gap-3">
        <div className="flex shrink-0 items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <h2 className="text-sm font-semibold text-foreground">
              {targetType === "kubernetes" ? "Pods" : "Containers"}
            </h2>
            <span className="rounded-full bg-muted px-2 py-0.5 font-mono text-xs text-muted-foreground">
              {services.length}
            </span>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => void fetchRuntime()}
            className="h-7 px-2.5 text-xs text-muted-foreground hover:text-foreground"
          >
            <RefreshCw className="size-3.5" />
            Refresh
          </Button>
        </div>

        {servicesError ? (
          <div className="rounded-xl border border-destructive/30 bg-destructive/8 px-4 py-3 text-sm text-destructive">
            {servicesError}
          </div>
        ) : loadingServices ? (
          <div className="rounded-xl border border-border bg-background px-4 py-5 text-sm text-muted-foreground">
            Inspecting runtime services...
          </div>
        ) : services.length === 0 ? (
          <div className="rounded-xl border border-dashed border-border bg-background/60 px-4 py-5 text-sm text-muted-foreground">
            No containers or workloads found yet. Deploy this project to start
            services.
          </div>
        ) : (
          <ul className="max-h-60 min-h-0 space-y-3 overflow-y-auto pr-0.5 lg:max-h-none lg:flex-1">
            {services.map((svc) => {
              const filterKey =
                targetType === "kubernetes" ? svc.container_name : svc.name
              const isLogSelected = selectedService === filterKey
              const status = serviceStatusMeta(svc)
              const detailText =
                svc.status_text &&
                svc.status_text.toLowerCase() !== status.label.toLowerCase()
                  ? svc.status_text
                  : ""

              return (
                <li
                  key={`${svc.name}-${svc.container_name}`}
                  className={cn(
                    "flex flex-col gap-2 rounded-xl border bg-background p-3 transition-colors",
                    isLogSelected
                      ? "border-foreground/30 ring-1 ring-foreground/10"
                      : "border-border",
                  )}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="truncate font-mono text-sm font-semibold text-foreground">
                          {svc.name}
                        </span>
                        <span
                          className={cn(
                            "inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2 py-0.5 text-xs font-medium",
                            status.badgeClass,
                          )}
                        >
                          <span
                            aria-hidden="true"
                            className={cn(
                              "size-1.5 rounded-full",
                              status.dotClass,
                            )}
                          />
                          {status.label}
                        </span>
                      </div>

                      <div className="space-y-0.5 text-xs text-muted-foreground">
                        {svc.image ? (
                          <div
                            title={svc.image}
                            className="truncate font-mono text-foreground/75"
                          >
                            {svc.image}
                          </div>
                        ) : null}
                        {detailText ? <div>{detailText}</div> : null}
                      </div>
                    </div>

                    <Button
                      type="button"
                      variant={isLogSelected ? "secondary" : "outline"}
                      size="sm"
                      onClick={() =>
                        setSelectedService(
                          isLogSelected ? ALL_SERVICES : filterKey,
                        )
                      }
                      className="h-7 shrink-0 px-2.5 text-xs"
                    >
                      <Terminal className="size-3.5" />
                      {isLogSelected ? "Filtering" : "Logs"}
                    </Button>
                  </div>

                  {svc.ports.length > 0 ? (
                    <div className="flex flex-wrap items-center gap-2 border-t border-border/60 pt-2.5">
                      {svc.ports.map((p) => {
                        const label = formatDockerPort(p)
                        const portKey = `${svc.container_name}-${p.host_ip ?? ""}-${p.published_port ?? 0}-${p.target_port}-${p.protocol}`
                        const isCopied = copiedPortKey === portKey
                        return (
                          <button
                            key={portKey}
                            type="button"
                            onClick={() => void handleCopyPort(portKey, label)}
                            title={
                              isCopied
                                ? `Copied ${label}`
                                : `Click to copy ${label}`
                            }
                            className={cn(
                              "inline-flex cursor-pointer items-center gap-1 rounded-md border px-2 py-1 font-mono text-xs transition-colors hover:bg-muted",
                              p.published_port
                                ? "border-border bg-muted/40 text-foreground"
                                : "border-border/70 text-muted-foreground",
                            )}
                          >
                            <span>{label}</span>
                            {isCopied ? (
                              <Check className="size-3 text-teal-600 dark:text-teal-400" />
                            ) : null}
                          </button>
                        )
                      })}
                    </div>
                  ) : null}
                </li>
              )
            })}
          </ul>
        )}
      </section>

      {/* Right column: Full-height Live Logs Terminal */}
      <section className="flex min-h-0 flex-col overflow-hidden rounded-xl border border-zinc-800 bg-zinc-950 text-zinc-100 shadow-xs">
        <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-zinc-800 bg-zinc-900/90 px-4 py-2">
          <div className="flex flex-wrap items-center gap-3">
            <div className="flex items-center gap-2 text-xs font-medium text-zinc-200">
              <Terminal className="size-3.5 text-zinc-400" />
              <span>Logs</span>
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
                className="h-7 min-w-[140px] border-zinc-700 bg-zinc-900 font-mono text-xs text-zinc-100"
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
              className="h-7 px-2 text-xs text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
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
              className="h-7 px-2 text-xs text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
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
              className="h-7 px-2 text-xs text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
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
          className="min-h-0 flex-1 overflow-auto p-4 font-mono text-xs leading-5 text-zinc-200 whitespace-pre-wrap break-words"
        >
          {projectState === "inactive" ? (
            <span className="text-zinc-500">
              Deploy this project to stream live container logs.
            </span>
          ) : lines.length === 0 ? (
            <span className="text-zinc-500">Waiting for log output...</span>
          ) : (
            lines.map((line, i) => <LogLine key={i} line={line} />)
          )}
        </pre>
      </section>
    </div>
  )
}
