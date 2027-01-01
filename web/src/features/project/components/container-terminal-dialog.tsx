import { useEffect, useState } from "react"
import { FitAddon } from "@xterm/addon-fit"
import { Terminal } from "@xterm/xterm"
import "@xterm/xterm/css/xterm.css"
import { RefreshCw, SquareTerminal } from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
import i18n from "@/i18n"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { ServiceRuntime, TargetType } from "../types"

type ShellChoice = "auto" | "bash" | "sh"
type ConnState = "connecting" | "connected" | "exited" | "error"

interface ContainerTerminalDialogProps {
  projectName: string
  targetType: TargetType
  service: ServiceRuntime | null
  onClose: () => void
}

function buildExecWsUrl(
  projectName: string,
  targetType: TargetType,
  service: ServiceRuntime,
  shell: ShellChoice,
  cols: number,
  rows: number,
): string {
  const proto = window.location.protocol === "https:" ? "wss:" : "ws:"
  const params = new URLSearchParams({
    service: targetType === "kubernetes" ? service.container_name : service.name,
    cols: String(cols),
    rows: String(rows),
  })
  if (shell !== "auto") {
    params.set("shell", shell)
  }
  return `${proto}//${window.location.host}/api/v1/projects/${encodeURIComponent(projectName)}/exec?${params.toString()}`
}

export default function ContainerTerminalDialog({
  projectName,
  targetType,
  service,
  onClose,
}: ContainerTerminalDialogProps) {
  const { t } = useTranslation()
  const [shell, setShell] = useState<ShellChoice>("auto")
  const [sessionNonce, setSessionNonce] = useState(0)
  const [connState, setConnState] = useState<ConnState>("connecting")
  const [errorMsg, setErrorMsg] = useState<string | null>(null)
  // Callback ref state ensures effect runs once DialogPortal mounts the terminal container.
  const [hostEl, setHostEl] = useState<HTMLDivElement | null>(null)

  function reconnect() {
    setConnState("connecting")
    setErrorMsg(null)
    setSessionNonce((n) => n + 1)
  }

  useEffect(() => {
    if (!service || !hostEl) return

    const term = new Terminal({
      cursorBlink: true,
      fontSize: 13,
      lineHeight: 1.35,
      fontFamily:
        'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace',
      theme: {
        background: "#111318",
        foreground: "#e4e4e7",
        cursor: "#2dd4bf",
        selectionBackground: "rgba(255, 255, 255, 0.16)",
      },
    })
    const fitAddon = new FitAddon()
    term.loadAddon(fitAddon)
    term.open(hostEl)
    const focusRaf = window.requestAnimationFrame(() => term.focus())

    try {
      fitAddon.fit()
    } catch {
      // Dialog layout may still be settling; ResizeObserver will refit immediately.
    }

    const initialCols = term.cols || 80
    const initialRows = term.rows || 24
    const ws = new WebSocket(
      buildExecWsUrl(
        projectName,
        targetType,
        service,
        shell,
        initialCols,
        initialRows,
      ),
    )
    ws.binaryType = "arraybuffer"

    let closedByCleanup = false

    const sendResize = () => {
      if (ws.readyState !== WebSocket.OPEN) return
      if (term.cols > 0 && term.rows > 0) {
        ws.send(
          JSON.stringify({
            type: "resize",
            cols: term.cols,
            rows: term.rows,
          }),
        )
      }
    }

    ws.onopen = () => {
      if (closedByCleanup) return
      setConnState("connected")
      setErrorMsg(null)
      try {
        fitAddon.fit()
      } catch {
        // Ignore fit errors during mount transition.
      }
      sendResize()
      term.focus()
    }

    ws.onmessage = (ev) => {
      if (closedByCleanup) return
      if (ev.data instanceof ArrayBuffer) {
        term.write(new Uint8Array(ev.data))
        return
      }
      if (typeof ev.data === "string") {
        try {
          const msg = JSON.parse(ev.data) as {
            type?: string
            message?: string
          }
          if (msg.type === "error" && msg.message) {
            setConnState("error")
            setErrorMsg(msg.message)
            term.writeln(`\r\n\x1b[31m[error] ${msg.message}\x1b[0m`)
          } else if (msg.type === "exit") {
            setConnState("exited")
            term.writeln(
              `\r\n\x1b[90m${i18n.t("projects.terminal.sessionExited")}\x1b[0m`,
            )
          }
        } catch {
          term.write(ev.data)
        }
      }
    }

    ws.onerror = () => {
      if (closedByCleanup) return
      setConnState("error")
      setErrorMsg((prev) => prev ?? i18n.t("projects.terminal.wsFailed"))
    }

    ws.onclose = (ev) => {
      if (closedByCleanup) return
      setConnState((cur) => (cur === "error" ? "error" : "exited"))
      if (ev.reason && ev.code !== 1000) {
        term.writeln(
          `\r\n\x1b[90m${i18n.t("projects.terminal.disconnected", { reason: ev.reason })}\x1b[0m`,
        )
      }
    }

    const inputDisp = term.onData((data) => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: "input", data }))
      }
    })

    const ro = new ResizeObserver(() => {
      try {
        fitAddon.fit()
        sendResize()
      } catch {
        // Ignore transient zero-size dialog frames.
      }
    })
    ro.observe(hostEl)

    return () => {
      closedByCleanup = true
      window.cancelAnimationFrame(focusRaf)
      ro.disconnect()
      inputDisp.dispose()
      if (
        ws.readyState === WebSocket.CONNECTING ||
        ws.readyState === WebSocket.OPEN
      ) {
        ws.close(1000, "closed by user")
      }
      term.dispose()
    }
  }, [projectName, targetType, service, shell, sessionNonce, hostEl])

  const displayName = service
    ? targetType === "kubernetes"
      ? service.container_name
      : service.name
    : ""

  const statusMeta =
    connState === "connected"
      ? { label: t("projects.terminal.connected"), dot: "bg-teal-400" }
      : connState === "connecting"
        ? { label: t("projects.terminal.connecting"), dot: "bg-amber-400" }
        : connState === "error"
          ? { label: t("projects.terminal.error"), dot: "bg-red-400" }
          : { label: t("projects.terminal.exited"), dot: "bg-zinc-500" }

  return (
    <Dialog open={service !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="flex h-[78vh] flex-col gap-0 overflow-hidden border-zinc-800 bg-[#111318] p-0 text-zinc-100 sm:max-w-5xl">
        <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-white/[0.07] bg-[#171a22] px-4 py-2.5 pr-12">
          <div className="flex min-w-0 items-center gap-2.5">
            <SquareTerminal className="size-4 shrink-0 text-zinc-400" />
            <div className="min-w-0">
              <DialogTitle className="truncate font-mono text-sm font-medium text-zinc-100">
                {displayName}
              </DialogTitle>
              <DialogDescription className="sr-only">
                {t("projects.terminal.desc", { name: displayName })}
              </DialogDescription>
            </div>
            <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-zinc-800 bg-zinc-950 px-2 py-0.5 text-[11px] text-zinc-300">
              <span className={cn("size-1.5 rounded-full", statusMeta.dot)} />
              {statusMeta.label}
            </span>
          </div>

          <div className="flex items-center gap-2">
            <Select
              value={shell}
              onValueChange={(v) => {
                if (v === "auto" || v === "bash" || v === "sh") {
                  setShell(v)
                  if (v !== shell) reconnect()
                }
              }}
            >
              <SelectTrigger
                size="sm"
                aria-label={t("projects.terminal.shellAria")}
                className="h-7 min-w-[92px] border-zinc-700 bg-zinc-900 font-mono text-xs text-zinc-100"
              >
                <SelectValue>
                  {shell === "auto" ? "bash / sh" : shell}
                </SelectValue>
              </SelectTrigger>
              <SelectContent align="end">
                <SelectGroup>
                  <SelectItem value="auto">bash / sh</SelectItem>
                  <SelectItem value="bash">bash</SelectItem>
                  <SelectItem value="sh">sh</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>

            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={reconnect}
              className="h-7 px-2 text-xs text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
            >
              <RefreshCw className="size-3" />
              {t("projects.terminal.reconnect")}
            </Button>
          </div>
        </div>

        {errorMsg ? (
          <div className="shrink-0 border-b border-red-500/30 bg-red-500/15 px-4 py-1.5 text-xs text-red-200">
            {errorMsg}
          </div>
        ) : null}

        <div
          ref={setHostEl}
          className="min-h-0 flex-1 overflow-hidden bg-[#111318] p-2.5"
        />
      </DialogContent>
    </Dialog>
  )
}
