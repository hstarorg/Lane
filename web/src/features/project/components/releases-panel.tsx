import { useEffect, useState } from "react"
import {
  Ban,
  Check,
  Copy,
  LoaderCircle,
  Minus,
  RotateCcw,
  X,
} from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { copyToClipboard } from "@/lib/utils"
import { getReleaseApi } from "../api"
import { formatDuration, formatRelativeTime } from "../format"
import type { Release, StepStatus, TargetType } from "../types"
import { ReleaseStatusBadge } from "./state-badge"

interface ReleasesPanelProps {
  releases: Release[]
  currentReleaseId: number | null
  targetType: TargetType
  initialSelectedId?: number
  onLoadSnapshot: (release: Release) => void
  onCancelRelease?: (releaseId: number) => void
}

function formatDateTime(iso: string, locale: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return new Intl.DateTimeFormat(locale, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).format(date)
}

function StepNode({
  status,
  order,
  label,
}: {
  status: StepStatus
  order: number
  label: string
}) {
  switch (status) {
    case "succeeded":
      return (
        <span
          aria-label={label}
          className="flex size-5 shrink-0 items-center justify-center rounded-full border border-teal-600/30 bg-teal-600/12 text-teal-700 dark:border-teal-400/35 dark:bg-teal-400/15 dark:text-teal-300"
        >
          <Check className="size-3" strokeWidth={2.5} />
        </span>
      )
    case "running":
      return (
        <span
          aria-label={label}
          className="flex size-5 shrink-0 items-center justify-center rounded-full border border-foreground/30 bg-foreground/8 text-foreground"
        >
          <LoaderCircle className="size-3 animate-spin" />
        </span>
      )
    case "failed":
      return (
        <span
          aria-label={label}
          className="flex size-5 shrink-0 items-center justify-center rounded-full border border-destructive/35 bg-destructive/10 text-destructive"
        >
          <X className="size-3" strokeWidth={2.5} />
        </span>
      )
    case "canceled":
      return (
        <span
          aria-label={label}
          className="flex size-5 shrink-0 items-center justify-center rounded-full border border-border bg-muted text-muted-foreground"
        >
          <Ban className="size-3" />
        </span>
      )
    case "skipped":
      return (
        <span
          aria-label={label}
          className="flex size-5 shrink-0 items-center justify-center rounded-full border border-dashed border-border bg-background text-muted-foreground"
        >
          <Minus className="size-3" />
        </span>
      )
    default:
      return (
        <span
          aria-label={label}
          className="flex size-5 shrink-0 items-center justify-center rounded-full border border-border bg-background font-mono text-[11px] text-muted-foreground"
        >
          {order}
        </span>
      )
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
  const { t, i18n } = useTranslation()
  const [selectedId, setSelectedId] = useState<number | null>(
    () => initialSelectedId ?? releases[0]?.id ?? null,
  )
  const [copiedStepKey, setCopiedStepKey] = useState<string | null>(null)

  const selected = releases.find((r) => r.id === selectedId) ?? releases[0]
  const [detail, setDetail] = useState<Release>()
  const [failure, setFailure] = useState<{ id: number; message: string }>()
  const detailId = selected && !selected.steps.length &&
    selected.status !== "pending" && selected.status !== "running"
    ? selected.id : undefined
  const activeEntry = detail && detail.id === detailId ? detail : selected

  useEffect(() => {
    if (detailId === undefined) return
    const controller = new AbortController()
    getReleaseApi(detailId, controller.signal)
      .then((release) => {
        if (!controller.signal.aborted) {
          setDetail(release)
          setFailure(undefined)
        }
      })
      .catch((err: Error) => {
        if (!controller.signal.aborted) setFailure({ id: detailId, message: err.message })
      })
    return () => controller.abort()
  }, [detailId])

  function stepStatusLabel(status: StepStatus): string | null {
    switch (status) {
      case "pending":
        return t("projects.releaseStatus.pending")
      case "running":
        return t("projects.releaseStatus.runningEllipsis")
      case "failed":
        return t("projects.releaseStatus.failed")
      case "canceled":
        return t("projects.releaseStatus.canceled")
      case "skipped":
        return t("projects.releaseStatus.skipped")
      default:
        return null
    }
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
        <p className="text-sm font-medium text-foreground">
          {t("projects.releases.emptyTitle")}
        </p>
        <p className="mt-1 max-w-sm text-sm text-muted-foreground">
          {t("projects.releases.emptyDesc")}
        </p>
      </div>
    )
  }

  return (
    <div className="grid h-full min-h-0 lg:grid-cols-[290px_minmax(0,1fr)] lg:divide-x lg:divide-border">
      <div className="flex min-h-0 flex-col bg-muted/10">
        <div className="shrink-0 border-b border-border bg-muted/30 px-4 py-2.5 text-sm font-medium text-muted-foreground">
          {t("projects.releases.historyHeader", { count: releases.length })}
        </div>
        <ul className="min-h-0 flex-1 divide-y divide-border overflow-y-auto">
          {releases.map((entry) => {
            const isSelected = activeEntry?.id === entry.id
            const isActive = entry.id === currentReleaseId
            return (
              <li key={entry.id}>
                <button
                  type="button"
                  onClick={() => setSelectedId(entry.id)}
                  className={cn(
                    "w-full space-y-1.5 px-4 py-3 text-left transition-colors",
                    isSelected ? "bg-background" : "hover:bg-muted/35",
                  )}
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-1.5 text-sm">
                      <span className="truncate font-medium text-foreground">
                        {formatRelativeTime(entry.created_at)}
                      </span>
                      {isActive ? (
                        <span className="shrink-0 rounded bg-teal-600/15 px-1.5 py-0.5 text-xs font-medium text-teal-700 dark:text-teal-300">
                          {t("projects.releases.current")}
                        </span>
                      ) : null}
                    </div>
                    <ReleaseStatusBadge status={entry.status} />
                  </div>

                  <div className="flex items-center justify-between text-xs text-muted-foreground">
                    <span className="truncate font-mono">
                      {entry.target_name}
                      {targetType === "kubernetes"
                        ? `/${entry.snapshot_k8s_namespace}`
                        : ""}
                    </span>
                    <span className="shrink-0">
                      {formatDateTime(entry.created_at, i18n.language)}
                    </span>
                  </div>
                </button>
              </li>
            )
          })}
        </ul>
      </div>

      {activeEntry ? (
        <div className="flex min-h-0 flex-col overflow-hidden">
          <div className="flex shrink-0 flex-wrap items-start justify-between gap-3 border-b border-border bg-background px-5 py-4">
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2.5">
                <h2 className="text-base font-semibold">
                  {formatDateTime(activeEntry.created_at, i18n.language)}
                </h2>
                <ReleaseStatusBadge status={activeEntry.status} />
              </div>
              <p className="text-sm text-muted-foreground">
                {t("projects.releases.targetPrefix")}{" "}
                <span className="font-mono text-foreground">
                  {activeEntry.target_name}
                </span>
                {targetType === "kubernetes" ? (
                  <>
                    {" "}
                    {t("projects.releases.inNamespace")}{" "}
                    <span className="font-mono text-foreground">
                      {activeEntry.snapshot_k8s_namespace}
                    </span>
                  </>
                ) : null}
                {" — "}
                {formatRelativeTime(activeEntry.created_at)}
              </p>
              {activeEntry.error_message ? (
                <p className="text-sm text-destructive">
                  {activeEntry.error_message}
                </p>
              ) : null}
            </div>

            <div className="flex items-center gap-2">
              {onCancelRelease &&
              (activeEntry.status === "pending" ||
                activeEntry.status === "running") ? (
                <Button
                  type="button"
                  variant="destructive"
                  size="sm"
                  onClick={() => onCancelRelease(activeEntry.id)}
                >
                  <Ban className="size-3.5" />
                  {t("common.cancel")}
                </Button>
              ) : null}
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={!activeEntry.steps.length}
                onClick={() => onLoadSnapshot(activeEntry)}
              >
                <RotateCcw className="size-3.5" />
                {t("projects.releases.restoreToEditor")}
              </Button>
            </div>
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
            {!activeEntry.steps.length && (
              failure && failure.id === detailId
                ? <p role="alert" className="text-sm text-destructive">{failure.message}</p>
                : <p role="status" className="text-sm text-muted-foreground">{t("common.loading")}</p>
            )}
            <ol className="max-w-4xl">
              {activeEntry.steps.map((step, index) => {
                const isLast = index === activeEntry.steps.length - 1
                const stepKey = `${activeEntry.id}:${step.step_order}`
                const statusText = stepStatusLabel(step.status)
                const isMuted =
                  step.status === "pending" || step.status === "skipped"
                const isCopied = copiedStepKey === stepKey

                return (
                  <li key={step.step_order} className="relative flex gap-3.5">
                    <div className="flex flex-col items-center pt-0.5">
                      <StepNode
                        status={step.status}
                        order={step.step_order}
                        label={t(`projects.releaseStatus.${step.status}`)}
                      />
                      {!isLast ? (
                        <span
                          aria-hidden="true"
                          className={cn(
                            "my-1.5 w-px flex-1",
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
                        !isLast ? "pb-6" : "pb-1",
                      )}
                    >
                      <div className="flex min-h-6 items-center justify-between gap-3">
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
                          {step.log_text ? (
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
                                  {t("common.copied")}
                                </>
                              ) : (
                                <>
                                  <Copy className="size-3" />
                                  {t("common.copy")}
                                </>
                              )}
                            </Button>
                          ) : null}
                        </div>
                      </div>

                      {step.error_message ? (
                        <p className="mt-2 rounded-md border border-destructive/25 bg-destructive/8 px-3 py-2 text-xs text-destructive">
                          {step.error_message}
                        </p>
                      ) : null}

                      {step.log_text ? (
                        <pre className="mt-2 max-h-96 overflow-auto rounded-md border border-border/70 bg-muted/35 px-3 py-2.5 font-mono text-xs leading-5 text-foreground/90 whitespace-pre-wrap break-words">
                          {step.log_text}
                        </pre>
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
