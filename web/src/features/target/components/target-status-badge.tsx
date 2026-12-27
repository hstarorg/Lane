import { cn } from "cn"
import type { TargetStatus } from "../types"

const STATUS_META: Record<
  TargetStatus,
  { label: string; badgeClass: string; dotClass: string }
> = {
  online: {
    label: "Online",
    badgeClass:
      "border-teal-600/20 bg-teal-600/10 text-teal-700 dark:border-teal-400/25 dark:bg-teal-400/10 dark:text-teal-300",
    dotClass: "bg-teal-600 dark:bg-teal-400",
  },
  waiting: {
    label: "Waiting",
    badgeClass:
      "border-sky-500/25 bg-sky-500/10 text-sky-700 dark:border-sky-400/25 dark:bg-sky-400/10 dark:text-sky-300",
    dotClass: "bg-sky-500 dark:bg-sky-400",
  },
  offline: {
    label: "Offline",
    badgeClass:
      "border-destructive/25 bg-destructive/10 text-destructive",
    dotClass: "bg-destructive",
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
        className={cn("size-1.5 rounded-full", meta.dotClass)}
      />
      {meta.label}
    </span>
  )
}
