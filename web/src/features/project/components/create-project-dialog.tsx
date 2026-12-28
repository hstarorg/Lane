import { useState, type FormEvent } from "react"
import { Link, useNavigate } from "react-router"
import { Boxes, Container } from "lucide-react"
import { cn } from "cn"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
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
import { Textarea } from "@/components/ui/textarea"
import { useProjectStore } from "../store-context"
import type { TargetType } from "../types"
import { TargetSelect } from "./target-select"

interface CreateProjectDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function CreateProjectDialog({
  open,
  onOpenChange,
}: CreateProjectDialogProps) {
  const navigate = useNavigate()
  const { targets, createProject } = useProjectStore()

  const [displayName, setDisplayName] = useState("")
  const [description, setDescription] = useState("")
  const [targetType, setTargetType] = useState<TargetType>("docker_compose")
  const [targetId, setTargetId] = useState<number | null>(null)
  const [namespace, setNamespace] = useState("default")
  const [useStarter, setUseStarter] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const compatibleTargets = targets.filter((t) => t.target_type === targetType)
  const effectiveTargetId: number | null = compatibleTargets.some(
    (t) => t.id === targetId,
  )
    ? targetId
    : ((compatibleTargets.find((t) => t.mode === "local") ??
        compatibleTargets[0])?.id ?? null)

  function handleTargetTypeChange(nextType: TargetType) {
    setTargetType(nextType)
    const preferred =
      targets.find((t) => t.target_type === nextType && t.mode === "local") ??
      targets.find((t) => t.target_type === nextType)
    setTargetId(preferred?.id ?? null)
  }

  function resetForm() {
    setDisplayName("")
    setDescription("")
    setTargetType("docker_compose")
    const defaultTarget = targets.find((t) => t.target_type === "docker_compose")
    setTargetId(defaultTarget?.id ?? null)
    setNamespace("default")
    setUseStarter(true)
    setError(null)
  }

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setError(null)

    const cleanName = displayName.trim()
    if (!cleanName) {
      setError("Enter a project name.")
      return
    }
    if (cleanName.length > 80) {
      setError("Project name must be at most 80 characters.")
      return
    }

    setSubmitting(true)
    try {
      const created = await createProject({
        display_name: cleanName,
        description,
        target_type: targetType,
        target_id: effectiveTargetId,
        k8s_namespace: namespace,
        use_starter_template: useStarter,
      })

      resetForm()
      onOpenChange(false)
      await navigate(`/projects/${created.name}`)
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to create project.",
      )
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
          <DialogTitle>New project</DialogTitle>
          <DialogDescription>
            An immutable identifier (<span className="font-mono">prj-xxxxxxxx</span>)
            is generated automatically for Compose projects, Kubernetes labels,
            and URLs.
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4" noValidate>
          <div className="space-y-1.5">
            <Label htmlFor="project-display-name">Project name</Label>
            <Input
              id="project-display-name"
              placeholder="Blog API"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              autoFocus
              className="h-9"
            />
          </div>

          <div className="space-y-1.5">
            <Label>Orchestration type</Label>
            <div className="grid grid-cols-2 gap-2.5">
              {(
                [
                  {
                    value: "docker_compose",
                    title: "Docker Compose",
                    hint: "Single compose.yaml",
                    icon: Container,
                  },
                  {
                    value: "kubernetes",
                    title: "Kubernetes",
                    hint: "Multi-doc manifest.yaml",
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
                    onClick={() => handleTargetTypeChange(option.value)}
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
                      <div className="text-xs text-muted-foreground">
                        {option.hint}
                      </div>
                    </div>
                  </button>
                )
              })}
            </div>
            <p className="text-xs text-muted-foreground">
              Orchestration type is fixed after creation.
            </p>
          </div>

          <div
            className={cn(
              "grid gap-4",
              targetType === "kubernetes" ? "sm:grid-cols-2" : "grid-cols-1",
            )}
          >
            <div className="space-y-1.5">
              <Label htmlFor="project-target">
                Delivery target{" "}
                <span className="font-normal text-muted-foreground">
                  (optional)
                </span>
              </Label>
              {compatibleTargets.length === 0 ? (
                <p className="rounded-lg border border-dashed border-border px-3 py-2 text-xs text-muted-foreground">
                  No matching target yet. You can create now and{" "}
                  <Link
                    to="/targets"
                    onClick={() => onOpenChange(false)}
                    className="font-medium text-foreground underline underline-offset-2"
                  >
                    add a target
                  </Link>{" "}
                  later.
                </p>
              ) : (
                <TargetSelect
                  id="project-target"
                  targets={compatibleTargets}
                  value={effectiveTargetId}
                  onChange={setTargetId}
                  className="h-9 w-full"
                />
              )}
            </div>

            {targetType === "kubernetes" ? (
              <div className="space-y-1.5">
                <Label htmlFor="project-namespace">Namespace</Label>
                <Input
                  id="project-namespace"
                  value={namespace}
                  onChange={(e) => setNamespace(e.target.value)}
                  placeholder="default"
                  className="h-9 font-mono text-sm"
                />
              </div>
            ) : null}
          </div>

          <div className="flex items-center gap-2">
            <Checkbox
              id="project-starter"
              checked={useStarter}
              onCheckedChange={(checked) => setUseStarter(Boolean(checked))}
            />
            <Label
              htmlFor="project-starter"
              className="cursor-pointer font-normal"
            >
              Pre-fill single-service starter{" "}
              <span className="font-mono text-xs text-muted-foreground">
                {targetType === "docker_compose"
                  ? "compose.yaml"
                  : "manifest.yaml"}
              </span>
            </Label>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="project-description">
              Description{" "}
              <span className="font-normal text-muted-foreground">
                (optional)
              </span>
            </Label>
            <Textarea
              id="project-description"
              rows={3}
              placeholder="What this service runs"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="resize-none"
            />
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
              Cancel
            </Button>
            <Button type="submit" disabled={submitting}>
              {submitting ? "Creating..." : "Create project"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
