import {
  Ban,
  CheckCircle2,
  CircleDashed,
  LoaderCircle,
  XCircle,
} from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
import type { ProjectState, ReleaseStatus, StepStatus } from "../types"

const PROJECT_STATE_STYLE: Record<
  ProjectState,
  { badgeClass: string; dotClass: string }
> = {
  running: {
    badgeClass:
      "border-teal-600/20 bg-teal-600/10 text-teal-700 dark:border-teal-400/25 dark:bg-teal-400/10 dark:text-teal-300",
    dotClass: "bg-teal-600 dark:bg-teal-400",
  },
  unhealthy: {
    badgeClass: "border-destructive/30 bg-destructive/10 text-destructive",
    dotClass: "bg-destructive",
  },
  stopped: {
    badgeClass:
      "border-amber-500/25 bg-amber-500/10 text-amber-700 dark:border-amber-400/25 dark:bg-amber-400/10 dark:text-amber-300",
    dotClass: "bg-amber-500 dark:bg-amber-400",
  },
  inactive: {
    badgeClass: "border-border bg-muted/70 text-muted-foreground",
    dotClass: "bg-muted-foreground/50",
  },
}

export function ProjectStateBadge({
  state,
  className,
}: {
  state: ProjectState
  className?: string
}) {
  const { t } = useTranslation()
  const style = PROJECT_STATE_STYLE[state]
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-xs font-medium",
        style.badgeClass,
        className,
      )}
    >
      <span
        aria-hidden="true"
        className={cn("size-1.5 rounded-full", style.dotClass)}
      />
      {t(`projects.state.${state}`)}
    </span>
  )
}

export function ReleaseStatusBadge({
  status,
}: {
  status: ReleaseStatus | StepStatus
}) {
  const { t } = useTranslation()
  switch (status) {
    case "succeeded":
      return (
        <span className="inline-flex items-center gap-1 text-xs font-medium text-teal-700 dark:text-teal-300">
          <CheckCircle2 className="size-3.5" />
          {t("projects.releaseStatus.succeeded")}
        </span>
      )
    case "failed":
      return (
        <span className="inline-flex items-center gap-1 text-xs font-medium text-destructive">
          <XCircle className="size-3.5" />
          {t("projects.releaseStatus.failed")}
        </span>
      )
    case "running":
      return (
        <span className="inline-flex items-center gap-1 text-xs font-medium text-foreground">
          <LoaderCircle className="size-3.5 animate-spin" />
          {t("projects.releaseStatus.running")}
        </span>
      )
    case "canceled":
      return (
        <span className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground">
          <Ban className="size-3.5" />
          {t("projects.releaseStatus.canceled")}
        </span>
      )
    case "skipped":
      return (
        <span className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground">
          <CircleDashed className="size-3.5" />
          {t("projects.releaseStatus.skipped")}
        </span>
      )
    default:
      return (
        <span className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground">
          <CircleDashed className="size-3.5" />
          {t("projects.releaseStatus.pending")}
        </span>
      )
  }
}
