import {
  memo,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react"
import {
  Check,
  Copy,
  Pause,
  Play,
  RefreshCw,
  SquareTerminal,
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
import { useProjectStore } from "../store-context"
import type {
  PortMapping,
  ProjectState,
  ServiceRuntime,
  TargetType,
} from "../types"

const MAX_LOG_LINES = 2000
export const ALL_SERVICES = "__all__"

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

  let body: ReactNode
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
          <span className="text-emerald-400">
            {rest.slice(tokenStart, tokenEnd)}
          </span>
          {rest.slice(tokenEnd)}
        </>
      )
    } else {
      body = rest
    }
  }

  return (
    <div className="min-h-6">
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

function serviceDotClass(svc: ServiceRuntime): string {
  const status = (svc.status_text || "").toLowerCase()
  if (
    svc.health === "unhealthy" ||
    svc.state === "restarting" ||
    svc.state === "dead" ||
    svc.state === "failed" ||
    status.startsWith("restarting")
  ) {
    return "bg-destructive"
  }
  if (svc.state === "running") {
    if (svc.health === "starting") return "bg-amber-500"
    return "bg-teal-600 dark:bg-teal-400"
  }
  if (svc.state === "pending" || svc.state === "starting") {
    return "bg-amber-500"
  }
  return "bg-muted-foreground/50"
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
  }, [projectName, syncProjectRuntimeState])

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
  onOpenShell?: (svc: ServiceRuntime) => void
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
  onOpenShell,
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

  const listLabel = targetType === "kubernetes" ? "Pods" : "Containers"
  const allLabel =
    targetType === "kubernetes" ? "All pods" : "All containers"

  return (
    <aside
      aria-label={listLabel}
      className="flex max-h-56 shrink-0 flex-col border-b border-border bg-muted/15 lg:h-full lg:max-h-none lg:w-64 lg:border-r lg:border-b-0 xl:w-72"
    >
      <div className="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-border px-3.5">
        <div className="flex items-center gap-1.5 text-xs font-medium text-foreground">
          <span>{listLabel}</span>
          {services.length > 0 ? (
            <span className="font-mono text-muted-foreground">
              {services.length}
            </span>
          ) : null}
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Refresh runtime status"
          title="Refresh runtime status"
          onClick={onRefresh}
          className="size-6 text-muted-foreground hover:text-foreground"
        >
          <RefreshCw className="size-3" />
        </Button>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto p-2">
        {error ? (
          <div className="space-y-2 rounded-lg border border-destructive/30 bg-destructive/5 p-2.5 text-xs text-destructive">
            <p className="break-words">{error}</p>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={onRefresh}
              className="h-6 px-2 text-xs text-destructive hover:text-destructive"
            >
              <RefreshCw className="size-3" />
              Retry
            </Button>
          </div>
        ) : loading && services.length === 0 ? (
          <div className="px-2 py-4 text-xs text-muted-foreground">
            Inspecting {listLabel.toLowerCase()}...
          </div>
        ) : services.length === 0 ? (
          <div className="px-2 py-4 text-xs text-muted-foreground">
            No {listLabel.toLowerCase()} found.
          </div>
        ) : (
          <ul className="space-y-2">
            {services.length > 1 ? (
              <li>
                <button
                  type="button"
                  onClick={() => onSelectServiceLogs(ALL_SERVICES)}
                  className={cn(
                    "flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-3 py-2 text-left text-xs transition-colors",
                    selectedService === ALL_SERVICES
                      ? "border-foreground/30 bg-background font-medium text-foreground shadow-xs"
                      : "border-border/70 bg-transparent text-muted-foreground hover:border-border hover:bg-background/60 hover:text-foreground",
                  )}
                >
                  <span className="inline-flex items-center gap-2">
                    <Terminal className="size-3.5 shrink-0" />
                    <span>{allLabel}</span>
                  </span>
                  <span className="font-mono text-[11px] text-muted-foreground">
                    {services.length}
                  </span>
                </button>
              </li>
            ) : null}

            {services.map((svc) => {
              const filterKey =
                targetType === "kubernetes" ? svc.container_name : svc.name
              const isLogSelected =
                selectedService === filterKey ||
                (services.length === 1 && selectedService === ALL_SERVICES)
              return (
                <li
                  key={`${svc.name}-${svc.container_name}`}
                  className={cn(
                    "overflow-hidden rounded-lg border transition-colors",
                    isLogSelected
                      ? "border-foreground/30 bg-background shadow-xs"
                      : "border-border/70 bg-transparent hover:border-border hover:bg-background/60",
                  )}
                >
                  <button
                    type="button"
                    onClick={() =>
                      onSelectServiceLogs(
                        isLogSelected && services.length > 1
                          ? ALL_SERVICES
                          : filterKey,
                      )
                    }
                    className="block w-full cursor-pointer px-3 py-2.5 text-left"
                  >
                    <div className="flex min-w-0 items-center gap-2">
                      <span
                        aria-label={svc.health || svc.state}
                        className={cn(
                          "size-2 shrink-0 rounded-full",
                          serviceDotClass(svc),
                        )}
                      />
                      <span className="truncate font-mono text-xs font-medium text-foreground">
                        {svc.name}
                      </span>
                    </div>

                    <div
                      title={svc.status_text || svc.state}
                      className="mt-1 truncate pl-4 text-[11px] tabular-nums text-muted-foreground"
                    >
                      {svc.status_text || svc.state}
                    </div>

                    {svc.image ? (
                      <div
                        title={svc.image}
                        className="mt-0.5 truncate pl-4 font-mono text-[11px] text-muted-foreground/80"
                      >
                        {svc.image}
                      </div>
                    ) : null}
                  </button>

                  {svc.ports.length > 0 || onOpenShell ? (
                    <div className="flex flex-wrap items-center justify-between gap-1.5 border-t border-border/50 bg-muted/20 px-3 py-1.5 pl-7">
                      <div className="flex min-w-0 flex-wrap gap-1">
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
                                "inline-flex cursor-pointer items-center gap-1 rounded border px-1.5 py-0.5 font-mono text-[11px] transition-colors hover:bg-muted",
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

                      {onOpenShell ? (
                        <button
                          type="button"
                          disabled={svc.state !== "running"}
                          onClick={() => onOpenShell(svc)}
                          title={
                            svc.state === "running"
                              ? `Open interactive shell in ${svc.name}`
                              : "Container is not running"
                          }
                          className="ml-auto inline-flex shrink-0 cursor-pointer items-center gap-1 rounded border border-border/70 bg-background px-1.5 py-0.5 font-mono text-[11px] text-foreground transition-colors hover:bg-muted disabled:cursor-not-allowed disabled:opacity-45"
                        >
                          <SquareTerminal className="size-3 text-muted-foreground" />
                          <span>Bash</span>
                        </button>
                      ) : null}
                    </div>
                  ) : null}
                </li>
              )
            })}
          </ul>
        )}
      </div>
    </aside>
  )
}

interface WorkspaceTerminalProps {
  projectName: string
  projectState: ProjectState
  targetType: TargetType
  services: ServiceRuntime[]
  selectedService: string
  onSelectedServiceChange: (next: string) => void
  hideServiceSelectOnDesktop?: boolean
}

export function WorkspaceTerminal({
  projectName,
  projectState,
  targetType,
  services,
  selectedService,
  onSelectedServiceChange,
  hideServiceSelectOnDesktop = false,
}: WorkspaceTerminalProps) {
  const [lines, setLines] = useState<string[]>([])
  const [paused, setPaused] = useState(false)
  const [streamError, setStreamError] = useState<string | null>(null)
  const [connected, setConnected] = useState(false)
  const [copied, setCopied] = useState(false)

  const logBoxRef = useRef<HTMLPreElement>(null)
  const stickToBottomRef = useRef(true)
  const pendingResetRef = useRef(false)
  const streamActive = projectState !== "inactive"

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
    if (paused || !streamActive) {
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
      pendingResetRef.current = true
    })

    es.addEventListener("log", (ev) => {
      try {
        const data = JSON.parse((ev as MessageEvent<string>).data) as {
          line?: string
        }
        if (data.line === undefined) return
        const replace = pendingResetRef.current
        pendingResetRef.current = false
        setLines((prev) => {
          const base = replace ? [] : prev
          const next = [...base, data.line!]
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
  }, [projectName, streamActive, selectedService, paused])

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

  async function handleCopy() {
    if (lines.length === 0) return
    const plain = lines.map((l) => l.replace(ANSI_STRIP_RE, "")).join("\n")
    if (!(await copyToClipboard(plain))) return
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }

  const selectedLabel =
    selectedService === ALL_SERVICES
      ? "All services"
      : (serviceOptions.find(([k]) => k === selectedService)?.[1] ??
        selectedService)

  return (
    <section
      aria-label="Container logs"
      className="flex h-full min-h-0 flex-col bg-zinc-950 text-zinc-100"
    >
      {/* Container Logs Toolbar */}
      <div className="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-zinc-800 bg-zinc-900/90 px-3.5">
        <div className="flex min-w-0 items-center gap-2.5">
          <div className="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium text-zinc-200">
            <Terminal className="size-3.5 text-zinc-400" />
            <span>Logs</span>
          </div>

          <div className={cn(hideServiceSelectOnDesktop && "lg:hidden")}>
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
          </div>
          {hideServiceSelectOnDesktop ? (
            <span className="hidden truncate font-mono text-xs text-zinc-400 lg:inline">
              {selectedLabel}
            </span>
          ) : null}

          <span className="inline-flex shrink-0 items-center gap-1.5 text-xs text-zinc-400">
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
        </div>

        <div className="flex shrink-0 items-center gap-1">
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
            onClick={() => void handleCopy()}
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
        </div>
      </div>

      {streamError ? (
        <div className="shrink-0 border-b border-destructive/40 bg-destructive/15 px-4 py-2 text-xs text-red-300">
          {streamError}
        </div>
      ) : null}

      <pre
        ref={logBoxRef}
        onScroll={handleLogScroll}
        className="min-h-0 flex-1 overflow-auto p-4 font-mono text-xs leading-6 text-zinc-200 whitespace-pre-wrap break-words"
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
  )
}
