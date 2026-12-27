import { useMemo, useState } from "react"
import {
  Ban,
  Check,
  ChevronRight,
  Copy,
  LoaderCircle,
  Minus,
  RotateCcw,
  X,
} from "lucide-react"
import { cn } from "cn"
import { Button } from "@/components/ui/button"
import { copyToClipboard } from "@/lib/utils"
import { formatDuration, formatRelativeTime } from "../format"
import type { Release, ReleaseStep, StepStatus, TargetType } from "../types"
import { ReleaseStatusBadge } from "./state-badge"

interface ReleasesPanelProps {
  releases: Release[]
  currentReleaseId: number | null
  targetType: TargetType
  initialSelectedId?: number
  onLoadSnapshot: (release: Release) => void
  onCancelRelease?: (releaseId: number) => void
}

function StepNode({
  status,
  order,
}: {
  status: StepStatus
  order: number
}) {
  switch (status) {
    case "succeeded":
      return (
        <span
          aria-label="Succeeded"
          className="flex size-6 shrink-0 items-center justify-center rounded-full border border-teal-600/30 bg-teal-600/12 text-teal-700 dark:border-teal-400/35 dark:bg-teal-400/15 dark:text-teal-300"
        >
          <Check className="size-3.5" strokeWidth={2.25} />
        </span>
      )
    case "running":
      return (
        <span
          aria-label="Running"
          className="flex size-6 shrink-0 items-center justify-center rounded-full border border-foreground/30 bg-foreground/8 text-foreground"
        >
          <LoaderCircle className="size-3.5 animate-spin" />
        </span>
      )
    case "failed":
      return (
        <span
          aria-label="Failed"
          className="flex size-6 shrink-0 items-center justify-center rounded-full border border-destructive/35 bg-destructive/10 text-destructive"
        >
          <X className="size-3.5" strokeWidth={2.25} />
        </span>
      )
    case "canceled":
      return (
        <span
          aria-label="Canceled"
          className="flex size-6 shrink-0 items-center justify-center rounded-full border border-border bg-muted text-muted-foreground"
        >
          <Ban className="size-3" />
        </span>
      )
    case "skipped":
      return (
        <span
          aria-label="Skipped"
          className="flex size-6 shrink-0 items-center justify-center rounded-full border border-dashed border-border bg-background text-muted-foreground"
        >
          <Minus className="size-3" />
        </span>
      )
    default:
      return (
        <span
          aria-label="Pending"
          className="flex size-6 shrink-0 items-center justify-center rounded-full border border-border bg-background font-mono text-xs text-muted-foreground"
        >
          {order}
        </span>
      )
  }
}

function stepStatusLabel(status: StepStatus): string | null {
  switch (status) {
    case "running":
      return "Running…"
    case "failed":
      return "Failed"
    case "canceled":
      return "Canceled"
    case "skipped":
      return "Skipped"
    default:
      return null
  }
}

function emptyOutputMessage(status: StepStatus): string {
  switch (status) {
    case "pending":
      return "Waiting for previous steps."
    case "running":
      return "Running…"
    case "skipped":
      return "Step skipped."
    case "canceled":
      return "Step canceled."
    default:
      return "No output recorded for this step."
  }
}

export function ReleasesPanel({
  releases,
  currentReleaseId,
  targetType,
  initialSelectedId,
  onLoadSnapshot,
  onCancelRelease,
}: ReleasesPanelProps) {
  const [selectedId, setSelectedId] = useState<number | null>(
    () => initialSelectedId ?? releases[0]?.id ?? null,
  )
  const [toggledSteps, setToggledSteps] = useState<Record<string, boolean>>({})
  const [copiedStepKey, setCopiedStepKey] = useState<string | null>(null)

  const activeRelease = useMemo(
    () =>
      releases.find((r) => r.id === selectedId) ?? releases[0] ?? undefined,
    [releases, selectedId],
  )

  function toggleStep(releaseId: number, step: ReleaseStep, expanded: boolean) {
    const key = `${releaseId}:${step.step_order}`
    setToggledSteps((prev) => ({ ...prev, [key]: !expanded }))
  }

  async function handleCopyLogs(copyKey: string, text: string) {
    if (!text) return
    if (!(await copyToClipboard(text))) return
    setCopiedStepKey(copyKey)
    setTimeout(() => {
      setCopiedStepKey((cur) => (cur === copyKey ? null : cur))
    }, 1500)
  }

  if (releases.length === 0) {
    return (
      <div className="flex h-full flex-col items-center justify-center px-6 py-14 text-center">
        <p className="text-sm font-medium text-foreground">No releases yet</p>
        <p className="mt-1 max-w-sm text-sm text-muted-foreground">
          Deploy this project to generate its first immutable release snapshot
          and five-step execution log.
        </p>
      </div>
    )
  }

  return (
    <div className="grid h-full min-h-0 lg:grid-cols-[290px_minmax(0,1fr)] lg:divide-x lg:divide-border">
      <div className="flex min-h-0 flex-col bg-muted/10">
        <div className="shrink-0 border-b border-border bg-muted/30 px-4 py-2.5 text-sm font-medium text-muted-foreground">
          Release history ({releases.length})
        </div>
        <ul className="min-h-0 flex-1 divide-y divide-border overflow-y-auto">
          {releases.map((release) => {
            const isSelected = activeRelease?.id === release.id
            const isActive = release.id === currentReleaseId
            return (
              <li key={release.id}>
                <button
                  type="button"
                  onClick={() => setSelectedId(release.id)}
                  className={cn(
                    "w-full space-y-1.5 px-4 py-3 text-left transition-colors",
                    isSelected ? "bg-background" : "hover:bg-muted/35",
                  )}
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-1.5 font-mono text-sm">
                      <span className="font-semibold text-foreground">
                        #{release.seq}
                      </span>
                      <span className="truncate text-foreground/85">
                        {release.version}
                      </span>
                      {isActive ? (
                        <span className="rounded bg-teal-600/15 px-1.5 py-0.5 font-sans text-xs font-medium text-teal-700 dark:text-teal-300">
                          Active
                        </span>
                      ) : null}
                    </div>
                    <ReleaseStatusBadge status={release.status} />
                  </div>

                  {release.note ? (
                    <p className="line-clamp-1 text-xs text-muted-foreground">
                      {release.note}
                    </p>
                  ) : null}

                  <div className="flex items-center justify-between text-xs text-muted-foreground">
                    <span className="font-mono">
                      {release.target_name}
                      {targetType === "kubernetes"
                        ? `/${release.snapshot_k8s_namespace}`
                        : ""}
                    </span>
                    <span>{formatRelativeTime(release.created_at)}</span>
                  </div>
                </button>
              </li>
            )
          })}
        </ul>
      </div>

      {activeRelease ? (
        <div className="flex min-h-0 flex-col overflow-hidden">
          <div className="flex shrink-0 flex-wrap items-start justify-between gap-3 border-b border-border bg-background px-5 py-4">
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2.5">
                <h2 className="font-mono text-base font-semibold">
                  Release #{activeRelease.seq}
                </h2>
                <span className="rounded border border-border bg-muted/50 px-2 py-0.5 font-mono text-xs">
                  {activeRelease.version}
                </span>
                <ReleaseStatusBadge status={activeRelease.status} />
              </div>
              <p className="text-sm text-muted-foreground">
                Target{" "}
                <span className="font-mono text-foreground">
                  {activeRelease.target_name}
                </span>
                {targetType === "kubernetes" ? (
                  <>
                    {" "}
                    in namespace{" "}
                    <span className="font-mono text-foreground">
                      {activeRelease.snapshot_k8s_namespace}
                    </span>
                  </>
                ) : null}
                {" — "}
                {formatRelativeTime(activeRelease.created_at)}
              </p>
              {activeRelease.note ? (
                <p className="text-sm text-foreground">{activeRelease.note}</p>
              ) : null}
              {activeRelease.error_message ? (
                <p className="text-sm text-destructive">
                  {activeRelease.error_message}
                </p>
              ) : null}
            </div>

            <div className="flex items-center gap-2">
              {onCancelRelease &&
              (activeRelease.status === "pending" ||
                activeRelease.status === "running") ? (
                <Button
                  type="button"
                  variant="destructive"
                  size="sm"
                  onClick={() => onCancelRelease(activeRelease.id)}
                >
                  <Ban className="size-3.5" />
                  Cancel
                </Button>
              ) : null}
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => onLoadSnapshot(activeRelease)}
              >
                <RotateCcw className="size-3.5" />
                Load YAML into editor
              </Button>
            </div>
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
            <ol className="max-w-4xl">
              {activeRelease.steps.map((step, index) => {
                const isLast = index === activeRelease.steps.length - 1
                const stepKey = `${activeRelease.id}:${step.step_order}`
                const defaultExpanded =
                  step.status === "running" || step.status === "failed"
                const isExpanded = toggledSteps[stepKey] ?? defaultExpanded
                const statusText = stepStatusLabel(step.status)
                const isMuted =
                  step.status === "pending" || step.status === "skipped"
                const isCopied = copiedStepKey === stepKey

                return (
                  <li key={step.step_order} className="relative flex gap-3.5">
                    <div className="flex flex-col items-center pt-1.5">
                      <StepNode status={step.status} order={step.step_order} />
                      {!isLast ? (
                        <span
                          aria-hidden="true"
                          className={cn(
                            "my-1 w-px flex-1",
                            step.status === "succeeded"
                              ? "bg-teal-600/35 dark:bg-teal-400/35"
                              : "bg-border",
                          )}
                        />
                      ) : null}
                    </div>

                    <div
                      className={cn(
                        "min-w-0 flex-1",
                        !isLast ? "pb-5" : "pb-1",
                      )}
                    >
                      <button
                        type="button"
                        aria-expanded={isExpanded}
                        onClick={() =>
                          toggleStep(activeRelease.id, step, isExpanded)
                        }
                        className="flex w-full items-center justify-between gap-3 rounded-lg px-2.5 py-1.5 -mx-2.5 text-left transition-colors hover:bg-muted/50"
                      >
                        <div className="flex min-w-0 items-center gap-2">
                          <span
                            className={cn(
                              "truncate text-sm font-medium",
                              step.status === "failed"
                                ? "text-destructive"
                                : isMuted
                                  ? "text-muted-foreground"
                                  : "text-foreground",
                            )}
                          >
                            {step.step_name}
                          </span>
                          {statusText ? (
                            <span
                              className={cn(
                                "shrink-0 text-xs",
                                step.status === "failed"
                                  ? "font-medium text-destructive"
                                  : "text-muted-foreground",
                              )}
                            >
                              {statusText}
                            </span>
                          ) : null}
                        </div>

                        <div className="flex shrink-0 items-center gap-2 text-muted-foreground">
                          {step.duration_ms > 0 ? (
                            <span className="font-mono text-xs">
                              {formatDuration(step.duration_ms)}
                            </span>
                          ) : null}
                          <ChevronRight
                            className={cn(
                              "size-4 transition-transform",
                              isExpanded && "rotate-90",
                            )}
                          />
                        </div>
                      </button>

                      {isExpanded ? (
                        <div className="mt-2 space-y-2">
                          {step.error_message ? (
                            <p className="rounded-md border border-destructive/25 bg-destructive/8 px-3 py-2 text-xs text-destructive">
                              {step.error_message}
                            </p>
                          ) : null}

                          {step.log_text ? (
                            <div className="overflow-hidden rounded-lg border border-border bg-muted/40">
                              <div className="flex items-center justify-between border-b border-border/60 px-3 py-1.5">
                                <span className="font-mono text-xs text-muted-foreground">
                                  {step.step_key}
                                </span>
                                <Button
                                  type="button"
                                  variant="ghost"
                                  size="sm"
                                  onClick={() =>
                                    handleCopyLogs(stepKey, step.log_text)
                                  }
                                  className="h-6 px-2 text-xs text-muted-foreground hover:text-foreground"
                                >
                                  {isCopied ? (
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
                              <pre className="max-h-72 overflow-auto p-3 font-mono text-xs leading-5 text-foreground/90 whitespace-pre-wrap break-words">
                                {step.log_text}
                              </pre>
                            </div>
                          ) : (
                            <p className="text-xs text-muted-foreground">
                              {emptyOutputMessage(step.status)}
                            </p>
                          )}
                        </div>
                      ) : null}
                    </div>
                  </li>
                )
              })}
            </ol>
          </div>
        </div>
      ) : null}
    </div>
  )
}
