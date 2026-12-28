import { useState, type FormEvent } from "react"
import { Boxes, Container } from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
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
import type { TargetType } from "../types"

const TARGET_NAME_RE = /^[a-z0-9][a-z0-9-]{0,47}[a-z0-9]$|^[a-z0-9]$/

interface CreateTargetDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  existingNames: string[]
  onCreate: (input: {
    name: string
    target_type: TargetType
    server_url: string
  }) => Promise<void>
}

export function CreateTargetDialog({
  open,
  onOpenChange,
  existingNames,
  onCreate,
}: CreateTargetDialogProps) {
  const { t } = useTranslation()
  const [name, setName] = useState("")
  const [targetType, setTargetType] = useState<TargetType>("docker_compose")
  const [serverUrl, setServerUrl] = useState(() => window.location.origin)
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setError(null)

    const slug = name.trim().toLowerCase()
    if (!slug) {
      setError(t("targets.errEnterName"))
      return
    }
    if (!TARGET_NAME_RE.test(slug)) {
      setError(t("targets.errNameFormat"))
      return
    }
    if (existingNames.includes(slug)) {
      setError(t("targets.errNameExists", { name: slug }))
      return
    }

    setSubmitting(true)
    try {
      await onCreate({
        name: slug,
        target_type: targetType,
        server_url: serverUrl.trim() || window.location.origin,
      })
      setName("")
      setTargetType("docker_compose")
      onOpenChange(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : t("targets.errCreate"))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) setError(null)
        onOpenChange(next)
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("targets.createTitle")}</DialogTitle>
          <DialogDescription>{t("targets.createDesc")}</DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4" noValidate>
          <div className="space-y-1.5">
            <Label htmlFor="target-name">{t("targets.targetNameLabel")}</Label>
            <Input
              id="target-name"
              placeholder="tokyo-vps-01"
              value={name}
              onChange={(e) => setName(e.target.value)}
              autoFocus
              className="h-9 font-mono text-sm"
            />
          </div>

          <div className="space-y-1.5">
            <Label>{t("targets.runtimeType")}</Label>
            <div className="grid grid-cols-2 gap-2.5">
              {(
                [
                  {
                    value: "docker_compose",
                    title: "Docker Compose",
                    hint: "docker run lane -agent",
                    icon: Container,
                  },
                  {
                    value: "kubernetes",
                    title: "Kubernetes",
                    hint: "kubectl apply Deployment",
                    icon: Boxes,
                  },
                ] as const
              ).map((option) => {
                const Icon = option.icon
                const active = targetType === option.value
                return (
                  <button
                    key={option.value}
                    type="button"
                    onClick={() => setTargetType(option.value)}
                    className={cn(
                      "flex items-start gap-2.5 rounded-lg border p-3 text-left transition-colors",
                      active
                        ? "border-foreground bg-muted/50"
                        : "border-border hover:bg-muted/30",
                    )}
                  >
                    <Icon className="mt-0.5 size-4 shrink-0 text-foreground" />
                    <div>
                      <div className="text-sm font-medium">{option.title}</div>
                      <div className="font-mono text-xs text-muted-foreground">
                        {option.hint}
                      </div>
                    </div>
                  </button>
                )
              })}
            </div>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="target-server-url">
              {t("targets.serverUrlLabel")}
            </Label>
            <Input
              id="target-server-url"
              value={serverUrl}
              onChange={(e) => setServerUrl(e.target.value)}
              placeholder="http://192.168.31.252:8080"
              className="h-9 font-mono text-sm"
            />
            <p className="text-xs text-muted-foreground">
              {t("targets.serverUrlHint")}
            </p>
          </div>

          {error ? (
            <div
              role="alert"
              className="rounded-lg border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive"
            >
              {error}
            </div>
          ) : null}

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
            >
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={submitting}>
              {submitting ? t("targets.creating") : t("targets.createSubmit")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
