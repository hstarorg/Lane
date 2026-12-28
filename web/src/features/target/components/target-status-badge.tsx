import { cn } from "cn"
import { useTranslation } from "react-i18next"
import { targetStatusDotClass, type TargetStatus } from "../types"

const STATUS_BADGE_CLASS: Record<TargetStatus, string> = {
  online:
    "border-teal-600/20 bg-teal-600/10 text-teal-700 dark:border-teal-400/25 dark:bg-teal-400/10 dark:text-teal-300",
  waiting: "border-border bg-muted/70 text-muted-foreground",
  offline: "border-destructive/25 bg-destructive/10 text-destructive",
}

export function TargetStatusBadge({
  status,
  className,
}: {
  status: TargetStatus
  className?: string
}) {
  const { t } = useTranslation()
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-xs font-medium",
        STATUS_BADGE_CLASS[status],
        className,
      )}
    >
      <span
        aria-hidden="true"
        className={cn(
          "size-1.5 rounded-full",
          targetStatusDotClass(status),
        )}
      />
      {t(`targets.status.${status}`)}
    </span>
  )
}
