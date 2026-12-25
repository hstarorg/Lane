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
import { useProjectStore } from "../store-context"
import type { TargetType } from "../types"
import { TargetSelect } from "./target-select"

const PROJECT_NAME_RE = /^[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$|^[a-z0-9]$/

interface CreateProjectDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function CreateProjectDialog({
  open,
  onOpenChange,
}: CreateProjectDialogProps) {
  const navigate = useNavigate()
  const { projects, targets, createProject } = useProjectStore()

  const [name, setName] = useState("")
  const [displayName, setDisplayName] = useState("")
  const [description, setDescription] = useState("")
  const [targetType, setTargetType] = useState<TargetType>("docker_compose")
  const [targetId, setTargetId] = useState<number>(0)
  const [namespace, setNamespace] = useState("default")
  const [useStarter, setUseStarter] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const compatibleTargets = targets.filter((t) => t.target_type === targetType)
  const effectiveTargetId = compatibleTargets.some((t) => t.id === targetId)
    ? targetId
    : ((compatibleTargets.find((t) => t.mode === "local") ?? compatibleTargets[0])?.id ?? 0)

  function handleTargetTypeChange(nextType: TargetType) {
    setTargetType(nextType)
    const preferred =
      targets.find((t) => t.target_type === nextType && t.mode === "local") ??
      targets.find((t) => t.target_type === nextType)
    setTargetId(preferred?.id ?? 0)
  }

  function resetForm() {
    setName("")
    setDisplayName("")
    setDescription("")
    setTargetType("docker_compose")
    const defaultTarget = targets.find((t) => t.target_type === "docker_compose")
    setTargetId(defaultTarget?.id ?? 0)
    setNamespace("default")
    setUseStarter(true)
    setError(null)
  }

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setError(null)

    const slug = name.trim().toLowerCase()
    if (!slug) {
      setError("Enter a project name.")
      return
    }
    if (!PROJECT_NAME_RE.test(slug)) {
      setError(
        "Use lowercase letters, numbers, and hyphens only (must start and end with a letter or number).",
      )
      return
    }
    if (projects.some((p) => p.name === slug)) {
      setError(`Project "${slug}" already exists.`)
      return
    }
    if (effectiveTargetId <= 0) {
      setError("Add a matching delivery target first before creating this project.")
      return
    }

    setSubmitting(true)
    try {
      const created = await createProject({
        name: slug,
        display_name: displayName,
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
            Choose a short identifier and orchestration type. You can switch
            between matching targets anytime later.
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4" noValidate>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="project-slug">Project name</Label>
              <Input
                id="project-slug"
                placeholder="blog-api"
                value={name}
                onChange={(e) => setName(e.target.value)}
                autoFocus
                className="h-9 font-mono text-sm"
              />
              <p className="text-xs text-muted-foreground">
                {targetType === "docker_compose"
                  ? `Maps to docker compose -p ${name.trim() || "<name>"}`
                  : `Injects label lane.io/project=${name.trim() || "<name>"}`}
              </p>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="project-display-name">Display name</Label>
              <Input
                id="project-display-name"
                placeholder="Blog API (optional)"
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                className="h-9"
              />
            </div>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="project-description">Description</Label>
            <Input
              id="project-description"
              placeholder="What this service runs (optional)"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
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
              Orchestration type is fixed after creation to keep release
              snapshots consistent.
            </p>
          </div>

          <div
            className={cn(
              "grid gap-4",
              targetType === "kubernetes" ? "sm:grid-cols-2" : "grid-cols-1",
            )}
          >
            <div className="space-y-1.5">
              <Label htmlFor="project-target">Delivery target</Label>
              {compatibleTargets.length === 0 ? (
                <p className="rounded-lg border border-dashed border-border px-3 py-2 text-xs text-muted-foreground">
                  No matching target available yet.{" "}
                  <Link
                    to="/targets"
                    onClick={() => onOpenChange(false)}
                    className="font-medium text-foreground underline underline-offset-2"
                  >
                    Add a target
                  </Link>{" "}
                  first.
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
            <Button
              type="submit"
              disabled={submitting || compatibleTargets.length === 0}
            >
              {submitting ? "Creating..." : "Create project"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
