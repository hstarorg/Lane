import { cn } from "cn"
import { targetStatusDotClass, type TargetStatus } from "../types"

const STATUS_META: Record<
  TargetStatus,
  { label: string; badgeClass: string }
> = {
  online: {
    label: "Online",
    badgeClass:
      "border-teal-600/20 bg-teal-600/10 text-teal-700 dark:border-teal-400/25 dark:bg-teal-400/10 dark:text-teal-300",
  },
  waiting: {
    label: "Waiting",
    badgeClass: "border-border bg-muted/70 text-muted-foreground",
  },
  offline: {
    label: "Offline",
    badgeClass:
      "border-destructive/25 bg-destructive/10 text-destructive",
  },
}

export function TargetStatusBadge({
  status,
  className,
}: {
  status: TargetStatus
  className?: string
}) {
  const meta = STATUS_META[status]
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-xs font-medium",
        meta.badgeClass,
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
      {meta.label}
    </span>
  )
}
