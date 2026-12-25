import { useMemo, useState } from "react"
import { Ban, Check, Copy, RotateCcw, Terminal } from "lucide-react"
import { cn } from "cn"
import { Button } from "@/components/ui/button"
import { copyToClipboard } from "@/lib/utils"
import { formatDuration, formatRelativeTime } from "../format"
import type { Release, TargetType } from "../types"
import { ReleaseStatusBadge } from "./state-badge"

interface ReleasesPanelProps {
  releases: Release[]
  currentReleaseId: number | null
  targetType: TargetType
  initialSelectedId?: number
  onLoadSnapshot: (release: Release) => void
  onCancelRelease?: (releaseId: number) => void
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
  const [selectedStepOrder, setSelectedStepOrder] = useState<number>(1)
  const [copied, setCopied] = useState(false)

  const activeRelease = useMemo(
    () =>
      releases.find((r) => r.id === selectedId) ?? releases[0] ?? undefined,
    [releases, selectedId],
  )

  const activeStep = useMemo(() => {
    if (!activeRelease) return undefined
    return (
      activeRelease.steps.find((s) => s.step_order === selectedStepOrder) ??
      activeRelease.steps[0]
    )
  }, [activeRelease, selectedStepOrder])

  function handleSelectRelease(release: Release) {
    setSelectedId(release.id)
    const failedStep = release.steps.find((s) => s.status === "failed")
    setSelectedStepOrder(failedStep?.step_order ?? 1)
  }

  async function handleCopyLogs() {
    if (!activeStep?.log_text) return
    if (!(await copyToClipboard(activeStep.log_text))) return
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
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
                  onClick={() => handleSelectRelease(release)}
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

          <div className="grid min-h-0 flex-1 xl:grid-cols-[250px_minmax(0,1fr)] xl:divide-x xl:divide-border">
            <ol className="divide-y divide-border overflow-y-auto bg-muted/10">
              {activeRelease.steps.map((step) => {
                const selected = activeStep?.step_order === step.step_order
                return (
                  <li key={step.step_order}>
                    <button
                      type="button"
                      onClick={() => setSelectedStepOrder(step.step_order)}
                      className={cn(
                        "flex w-full items-center justify-between gap-2 px-4 py-3 text-left transition-colors",
                        selected ? "bg-background" : "hover:bg-muted/35",
                      )}
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-2 text-sm font-medium text-foreground">
                          <span className="font-mono text-muted-foreground">
                            {step.step_order}
                          </span>
                          <span className="truncate">{step.step_name}</span>
                        </div>
                        <div className="mt-1 pl-4">
                          <ReleaseStatusBadge status={step.status} />
                        </div>
                      </div>
                      <span className="shrink-0 font-mono text-xs text-muted-foreground">
                        {formatDuration(step.duration_ms)}
                      </span>
                    </button>
                  </li>
                )
              })}
            </ol>

            <div className="flex min-h-0 flex-col bg-zinc-950 text-zinc-100">
              <div className="flex shrink-0 items-center justify-between border-b border-zinc-800 bg-zinc-900/90 px-4 py-2.5">
                <div className="flex items-center gap-2 text-sm text-zinc-300">
                  <Terminal className="size-4 text-zinc-500" />
                  <span className="font-mono">
                    {activeStep?.step_key ?? "logs"}
                  </span>
                  <span className="text-xs text-zinc-500">
                    {activeStep?.step_name}
                  </span>
                </div>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={handleCopyLogs}
                  disabled={!activeStep?.log_text}
                  className="text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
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

              <pre className="min-h-0 flex-1 overflow-auto p-4 font-mono text-sm leading-6 text-zinc-200 whitespace-pre-wrap">
                {activeStep?.log_text
                  ? activeStep.log_text
                  : "No output recorded for this step."}
              </pre>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  )
}
