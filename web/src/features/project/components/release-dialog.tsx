import { useState, type FormEvent } from "react"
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
import { Textarea } from "@/components/ui/textarea"
import type { Project, TargetSummary } from "../types"

const PIPELINE_STEPS = [
  "Preflight",
  "Prepare",
  "Pull",
  "Apply",
  "Verify",
] as const

interface ReleaseDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  project: Project
  target: TargetSummary | undefined
  nextSeq: number
  onConfirm: (input: { version: string; note: string }) => void
}

export function ReleaseDialog({
  open,
  onOpenChange,
  project,
  target,
  nextSeq,
  onConfirm,
}: ReleaseDialogProps) {
  const [version, setVersion] = useState("")
  const [note, setNote] = useState("")

  const actionVerb =
    project.state === "inactive"
      ? "Deploy"
      : project.state === "stopped"
        ? "Start"
        : "Release update"

  function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    onConfirm({ version, note })
    setVersion("")
    setNote("")
    onOpenChange(false)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>
            {actionVerb} {project.display_name || project.name}
          </DialogTitle>
          <DialogDescription>
            Creates immutable release{" "}
            <span className="font-mono text-foreground">#{nextSeq}</span> from
            the current workspace snapshot.
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="rounded-lg border border-border bg-muted/35 p-3.5 text-sm">
            <dl className="grid grid-cols-2 gap-y-2">
              <dt className="text-muted-foreground">Target</dt>
              <dd className="font-mono text-foreground">
                {project.target_id === null
                  ? "No target"
                  : (target?.name ?? `target-${project.target_id}`)}
              </dd>
              {project.target_type === "kubernetes" ? (
                <>
                  <dt className="text-muted-foreground">Namespace</dt>
                  <dd className="font-mono text-foreground">
                    {project.k8s_namespace}
                  </dd>
                </>
              ) : null}
              <dt className="text-muted-foreground">Pipeline</dt>
              <dd className="text-xs text-foreground">
                {PIPELINE_STEPS.join(" → ")}
              </dd>
            </dl>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="release-version">
              Version / image tag{" "}
              <span className="font-normal text-muted-foreground">
                (optional)
              </span>
            </Label>
            <Input
              id="release-version"
              placeholder={`r${nextSeq}`}
              value={version}
              onChange={(e) => setVersion(e.target.value)}
              className="h-9 font-mono text-sm"
              autoFocus
            />
            <p className="text-xs text-muted-foreground">
              Injected as{" "}
              <span className="font-mono text-foreground">{"${VERSION}"}</span>{" "}
              during manifest rendering.
            </p>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="release-note">
              Release note{" "}
              <span className="font-normal text-muted-foreground">
                (optional)
              </span>
            </Label>
            <Textarea
              id="release-note"
              rows={2}
              placeholder="Summary of what changed in this release"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              className="text-sm"
            />
          </div>

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={!target || !target.is_online}>
              {!target
                ? "No target"
                : !target.is_online
                  ? "Target offline"
                  : actionVerb}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
