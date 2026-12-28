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
  PanelLeftClose,
  PanelLeftOpen,
  Pause,
  Play,
  RefreshCw,
  Search,
  SquareTerminal,
  Terminal,
  Trash2,
} from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
import i18n from "@/i18n"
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
  "text-teal-400",
  "text-sky-400",
  "text-indigo-400",
  "text-amber-400",
  "text-emerald-400",
  "text-violet-400",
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

function isWildcardHost(ip?: string): boolean {
  return !ip || ip === "0.0.0.0" || ip === "::" || ip === "[::]"
}

function formatDockerPort(p: PortMapping): string {
  const proto = p.protocol || "tcp"
  if (!p.published_port) {
    return `${p.target_port}/${proto}`
  }
  const host = isWildcardHost(p.host_ip)
    ? ""
    : p.host_ip!.includes(":") && !p.host_ip!.startsWith("[")
      ? `[${p.host_ip}]`
      : p.host_ip!
  const target = p.target_port ? `→${p.target_port}/${proto}` : `/${proto}`
  return host ? `${host}:${p.published_port}${target}` : `${p.published_port}${target}`
}

// Collapse duplicate Docker IPv4/IPv6 wildcard bindings (0.0.0.0 + [::]) into one chip.
function dedupePorts(ports: PortMapping[]): { key: string; label: string; published: boolean }[] {
  const seen = new Set<string>()
  const out: { key: string; label: string; published: boolean }[] = []
  for (const p of ports) {
    const label = formatDockerPort(p)
    if (seen.has(label)) continue
    seen.add(label)
    out.push({ key: label, label, published: Boolean(p.published_port) })
  }
  return out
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
              : i18n.t("projects.runtime.errInspect"),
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
  const { t } = useTranslation()
  const [copiedPortKey, setCopiedPortKey] = useState<string | null>(null)
  const [filterQuery, setFilterQuery] = useState("")
  const [collapsed, setCollapsed] = useState(false)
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

  const showFilter = services.length > 6
  const filteredServices = useMemo(() => {
    const q = filterQuery.trim().toLowerCase()
    if (!showFilter || !q) return services
    return services.filter(
      (s) =>
        s.name.toLowerCase().includes(q) ||
        s.container_name.toLowerCase().includes(q) ||
        (s.image || "").toLowerCase().includes(q),
    )
  }, [services, filterQuery, showFilter])

  if (projectState === "inactive" && services.length === 0 && !error) {
    return null
  }

  const listLabel =
    targetType === "kubernetes"
      ? t("projects.runtime.pods")
      : t("projects.runtime.containers")
  const listLabelLower = listLabel.toLowerCase()
  const allLabel =
    targetType === "kubernetes"
      ? t("projects.runtime.allPods")
      : t("projects.runtime.allContainers")

  if (collapsed) {
    return (
      <aside
        aria-label={listLabel}
        className="flex shrink-0 items-center justify-between gap-2 rounded-xl border border-border/80 bg-card px-2.5 py-2 shadow-2xs lg:h-full lg:w-11 lg:flex-col lg:justify-start lg:px-0 lg:py-2.5"
      >
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={t("projects.runtime.expand", { label: listLabelLower })}
          title={t("projects.runtime.expand", { label: listLabelLower })}
          onClick={() => setCollapsed(false)}
          className="size-7 text-muted-foreground hover:text-foreground"
        >
          <PanelLeftOpen className="size-3.5" />
        </Button>
        {services.length > 0 ? (
          <span
            title={`${services.length} ${listLabelLower}`}
            className="rounded-full bg-muted px-1.5 py-0.5 font-mono text-[10px] font-medium tabular-nums text-muted-foreground"
          >
            {services.length}
          </span>
        ) : null}
      </aside>
    )
  }

  return (
    <aside
      aria-label={listLabel}
      className="flex max-h-56 shrink-0 flex-col overflow-hidden rounded-xl border border-border/80 bg-card shadow-2xs lg:h-full lg:max-h-none lg:w-64 xl:w-72"
    >
      <div className="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-border/70 px-3">
        <div className="flex items-center gap-1.5 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
          <span>{listLabel}</span>
          {services.length > 0 ? (
            <span className="rounded-full bg-muted px-1.5 py-0.5 font-mono text-[10px] font-medium tabular-nums text-muted-foreground">
              {services.length}
            </span>
          ) : null}
        </div>
        <div className="flex items-center gap-0.5">
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={t("projects.runtime.refreshStatus")}
            title={t("projects.runtime.refreshStatus")}
            onClick={onRefresh}
            className="size-6 text-muted-foreground hover:text-foreground"
          >
            <RefreshCw className="size-3" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={t("projects.runtime.collapse", {
              label: listLabelLower,
            })}
            title={t("projects.runtime.collapse", { label: listLabelLower })}
            onClick={() => setCollapsed(true)}
            className="size-6 text-muted-foreground hover:text-foreground"
          >
            <PanelLeftClose className="size-3.5" />
          </Button>
        </div>
      </div>

      {showFilter ? (
        <div className="shrink-0 border-b border-border/60 p-2">
          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
            <input
              type="search"
              value={filterQuery}
              onChange={(e) => setFilterQuery(e.target.value)}
              placeholder={t("projects.runtime.filterPlaceholder", {
                label: listLabelLower,
              })}
              aria-label={t("projects.runtime.filterPlaceholder", {
                label: listLabelLower,
              })}
              className="h-7 w-full rounded-md border border-input bg-background pr-2 pl-7 text-xs text-foreground placeholder:text-muted-foreground focus:border-ring focus:outline-none"
            />
          </div>
        </div>
      ) : null}

      <div className="min-h-0 flex-1 overflow-y-auto">
        {error ? (
          <div className="m-2.5 space-y-2 rounded-lg border border-destructive/30 bg-destructive/5 p-2.5 text-xs text-destructive">
            <p className="break-words">{error}</p>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={onRefresh}
              className="h-6 px-2 text-xs text-destructive hover:text-destructive"
            >
              <RefreshCw className="size-3" />
              {t("common.retry")}
            </Button>
          </div>
        ) : loading && services.length === 0 ? (
          <div className="px-3.5 py-4 text-xs text-muted-foreground">
            {t("projects.runtime.inspecting", { label: listLabelLower })}
          </div>
        ) : services.length === 0 ? (
          <div className="px-3.5 py-4 text-xs text-muted-foreground">
            {t("projects.runtime.noneFound", { label: listLabelLower })}
          </div>
        ) : (
          <ul className="divide-y divide-border/50">
            {services.length > 1 && !filterQuery.trim() ? (
              <li>
                <button
                  type="button"
                  onClick={() => onSelectServiceLogs(ALL_SERVICES)}
                  className={cn(
                    "relative flex w-full cursor-pointer items-center justify-between gap-2 px-3 py-2 text-left text-xs transition-colors",
                    selectedService === ALL_SERVICES
                      ? "bg-muted/65 font-medium text-foreground before:absolute before:inset-y-1.5 before:left-0 before:w-0.5 before:rounded-full before:bg-teal-600 dark:before:bg-teal-400"
                      : "text-muted-foreground hover:bg-muted/35 hover:text-foreground",
                  )}
                >
                  <span className="inline-flex items-center gap-2">
                    <Terminal className="size-3.5 shrink-0" />
                    <span>{allLabel}</span>
                  </span>
                  <span className="font-mono text-[11px] tabular-nums text-muted-foreground">
                    {services.length}
                  </span>
                </button>
              </li>
            ) : null}

            {filteredServices.length === 0 ? (
              <li className="px-3.5 py-6 text-center text-xs text-muted-foreground">
                {t("projects.runtime.noMatching", { label: listLabelLower })}
              </li>
            ) : (
              filteredServices.map((svc) => {
                const filterKey =
                  targetType === "kubernetes" ? svc.container_name : svc.name
                const isLogSelected =
                  selectedService === filterKey ||
                  (services.length === 1 && selectedService === ALL_SERVICES)
                const ports = dedupePorts(svc.ports)
                return (
                  <li
                    key={`${svc.name}-${svc.container_name}`}
                    className={cn(
                      "relative px-3 py-2 transition-colors",
                      isLogSelected
                        ? "bg-muted/55 before:absolute before:inset-y-1.5 before:left-0 before:w-0.5 before:rounded-full before:bg-teal-600 dark:before:bg-teal-400"
                        : "hover:bg-muted/30",
                    )}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <button
                        type="button"
                        onClick={() =>
                          onSelectServiceLogs(
                            isLogSelected && services.length > 1
                              ? ALL_SERVICES
                              : filterKey,
                          )
                        }
                        className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-left"
                      >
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
                      </button>

                      {onOpenShell ? (
                        <button
                          type="button"
                          disabled={svc.state !== "running"}
                          onClick={() => onOpenShell(svc)}
                          title={
                            svc.state === "running"
                              ? t("projects.runtime.openShell", {
                                  name: svc.name,
                                })
                              : t("projects.runtime.notRunning")
                          }
                          className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-md border border-border/80 bg-background px-1.5 py-0.5 font-mono text-[11px] font-medium text-foreground transition-colors hover:bg-muted disabled:cursor-not-allowed disabled:opacity-45"
                        >
                          <SquareTerminal className="size-3 text-muted-foreground" />
                          <span>{t("projects.runtime.bash")}</span>
                        </button>
                      ) : null}
                    </div>

                    <button
                      type="button"
                      onClick={() =>
                        onSelectServiceLogs(
                          isLogSelected && services.length > 1
                            ? ALL_SERVICES
                            : filterKey,
                        )
                      }
                      title={[svc.status_text || svc.state, svc.image]
                        .filter(Boolean)
                        .join(" · ")}
                      className="mt-0.5 block w-full cursor-pointer truncate pl-4 text-left text-[11px] tabular-nums text-muted-foreground"
                    >
                      <span>{svc.status_text || svc.state}</span>
                      {svc.image ? (
                        <span className="font-mono text-muted-foreground/75">
                          {" · "}
                          {svc.image}
                        </span>
                      ) : null}
                    </button>

                    {ports.length > 0 ? (
                      <div className="mt-1.5 flex flex-wrap gap-1 pl-4">
                        {ports.map((p) => {
                          const portKey = `${svc.container_name}-${p.key}`
                          const isCopied = copiedPortKey === portKey
                          return (
                            <button
                              key={portKey}
                              type="button"
                              onClick={() =>
                                void handleCopyPort(portKey, p.label)
                              }
                              title={
                                isCopied
                                  ? t("targets.copiedProjectId", {
                                      name: p.label,
                                    })
                                  : t("targets.clickToCopy", { name: p.label })
                              }
                              className={cn(
                                "inline-flex cursor-pointer items-center gap-1 rounded border px-1.5 py-0.5 font-mono text-[10px] tabular-nums transition-colors hover:bg-muted",
                                p.published
                                  ? "border-border/80 bg-background text-foreground"
                                  : "border-border/60 text-muted-foreground",
                              )}
                            >
                              <span>{p.label}</span>
                              {isCopied ? (
                                <Check className="size-2.5 text-teal-600 dark:text-teal-400" />
                              ) : null}
                            </button>
                          )
                        })}
                      </div>
                    ) : null}
                  </li>
                )
              })
            )}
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
  const { t } = useTranslation()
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
      ? t("projects.runtime.allServices")
      : (serviceOptions.find(([k]) => k === selectedService)?.[1] ??
        selectedService)

  return (
    <section
      aria-label={t("projects.runtime.logsAria")}
      className="flex h-full min-h-0 flex-col overflow-hidden rounded-xl border border-zinc-800/80 bg-[#111318] text-zinc-100 shadow-sm dark:border-white/[0.08]"
    >
      {/* Container Logs Toolbar */}
      <div className="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-white/[0.07] bg-[#171a22] px-3.5">
        <div className="flex min-w-0 items-center gap-2.5">
          <div className="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium text-zinc-200">
            <Terminal className="size-3.5 text-zinc-400" />
            <span>{t("projects.runtime.logsTitle")}</span>
          </div>

          {serviceOptions.length > 1 ? (
            <div className={cn(hideServiceSelectOnDesktop && "lg:hidden")}>
              <Select
                value={selectedService}
                onValueChange={(v) => {
                  if (v) onSelectedServiceChange(v)
                }}
              >
                <SelectTrigger
                  size="sm"
                  aria-label={t("projects.runtime.filterLogsAria")}
                  className="h-7 min-w-[130px] border-white/10 bg-[#111318] font-mono text-xs text-zinc-100"
                >
                  <SelectValue>{selectedLabel}</SelectValue>
                </SelectTrigger>
                <SelectContent align="start">
                  <SelectGroup>
                    <SelectItem value={ALL_SERVICES}>
                      {t("projects.runtime.allServices")}
                    </SelectItem>
                    {serviceOptions.map(([key, label]) => (
                      <SelectItem key={key} value={key}>
                        <span className="font-mono text-xs">{label}</span>
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>
          ) : serviceOptions.length === 1 ? (
            <span className="truncate font-mono text-xs text-zinc-400">
              {serviceOptions[0][1]}
            </span>
          ) : null}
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
              ? t("projects.runtime.inactive")
              : paused
                ? t("projects.runtime.paused")
                : connected
                  ? t("projects.runtime.live")
                  : t("projects.runtime.connecting")}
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
                {t("projects.runtime.resume")}
              </>
            ) : (
              <>
                <Pause className="size-3" />
                {t("projects.runtime.pause")}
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
            {t("projects.runtime.clear")}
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
                {t("common.copied")}
              </>
            ) : (
              <>
                <Copy className="size-3" />
                {t("common.copy")}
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
        className="min-h-0 flex-1 overflow-auto px-4 pt-3 pb-4 font-mono text-xs leading-6 text-zinc-200 whitespace-pre-wrap break-words"
      >
        {projectState === "inactive" ? (
          <span className="text-zinc-500">
            {t("projects.runtime.emptyInactive")}
          </span>
        ) : lines.length === 0 ? (
          <span className="text-zinc-500">
            {t("projects.runtime.waitingOutput")}
          </span>
        ) : (
          lines.map((line, i) => <LogLine key={i} line={line} />)
        )}
      </pre>
    </section>
  )
}
