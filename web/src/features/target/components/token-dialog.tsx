import { useMemo, useState } from "react"
import { Check, Copy, ShieldAlert, Terminal } from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { copyToClipboard } from "@/lib/utils"
import {
  buildInstallCommand,
  decodeAgentToken,
  encodeAgentToken,
} from "../install"
import type { IssuedAgentToken } from "../types"

interface TokenDialogProps {
  issued: IssuedAgentToken | null
  onClose: () => void
}

export function TokenDialog({ issued, onClose }: TokenDialogProps) {
  const decoded = useMemo(
    () => (issued ? decodeAgentToken(issued.token) : null),
    [issued],
  )
  const [serverUrl, setServerUrl] = useState(
    () => decoded?.serverUrl || window.location.origin,
  )
  const [copiedField, setCopiedField] = useState<"token" | "command" | null>(
    null,
  )

  const token = useMemo(() => {
    if (!issued) return ""
    if (!decoded) return issued.token
    return encodeAgentToken(serverUrl || window.location.origin, decoded.secret)
  }, [issued, decoded, serverUrl])

  const command = useMemo(() => {
    if (!issued) return ""
    return buildInstallCommand(issued.targetType, token, issued.targetName)
  }, [issued, token])

  async function copyValue(kind: "token" | "command", text: string) {
    if (!(await copyToClipboard(text))) return
    setCopiedField(kind)
    setTimeout(() => setCopiedField(null), 1500)
  }

  return (
    <Dialog open={issued !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {issued?.reason === "reset"
              ? `New agent token for ${issued.targetName}`
              : `Connect ${issued?.targetName ?? "target"}`}
          </DialogTitle>
          <DialogDescription>
            Run this command on the remote{" "}
            {issued?.targetType === "kubernetes"
              ? "Kubernetes cluster"
              : "Docker host"}
            . The agent polls Lane over outbound HTTP/HTTPS with zero inbound
            ports required.
          </DialogDescription>
        </DialogHeader>

        <div className="min-w-0 space-y-4">
          <div className="flex items-start gap-2.5 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3.5 py-2.5 text-sm text-amber-800 dark:text-amber-200">
            <ShieldAlert className="mt-0.5 size-4 shrink-0" />
            <span>
              This self-contained token is displayed once. Lane stores only the
              SHA-256 hash of its secret. If you lose it, use Reset token to
              issue a new one.
            </span>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="issued-server-url">
              Control plane URL embedded in token
            </Label>
            <Input
              id="issued-server-url"
              value={serverUrl}
              onChange={(e) => setServerUrl(e.target.value)}
              placeholder="http://192.168.31.252:8080"
              className="h-9 font-mono text-sm"
            />
            <p className="text-xs text-muted-foreground">
              Make sure the remote node can reach this HTTP or HTTPS address.
            </p>
          </div>

          <div className="space-y-1.5">
            <div className="flex items-center justify-between">
              <Label>Agent token</Label>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => copyValue("token", token)}
              >
                {copiedField === "token" ? (
                  <>
                    <Check className="size-3.5" />
                    Copied
                  </>
                ) : (
                  <>
                    <Copy className="size-3.5" />
                    Copy token
                  </>
                )}
              </Button>
            </div>
            <div className="max-w-full rounded-lg border border-border bg-muted/40 px-3 py-2 font-mono text-xs break-all text-foreground">
              {token}
            </div>
          </div>

          <div className="min-w-0 overflow-hidden rounded-xl border border-border bg-zinc-950 text-zinc-100">
            <div className="flex items-center justify-between border-b border-zinc-800 bg-zinc-900/90 px-4 py-2">
              <div className="flex items-center gap-2 text-sm text-zinc-300">
                <Terminal className="size-4 text-zinc-500" />
                <span>
                  {issued?.targetType === "kubernetes"
                    ? "Kubernetes install manifest"
                    : "Docker host install command"}
                </span>
              </div>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => copyValue("command", command)}
                className="text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
              >
                {copiedField === "command" ? (
                  <>
                    <Check className="size-3.5" />
                    Copied
                  </>
                ) : (
                  <>
                    <Copy className="size-3.5" />
                    Copy command
                  </>
                )}
              </Button>
            </div>
            <pre className="max-h-72 overflow-auto p-4 font-mono text-sm leading-6 text-zinc-200">
              {command}
            </pre>
          </div>
        </div>

        <DialogFooter>
          <Button type="button" onClick={onClose}>
            Done
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
