import { cn } from "cn"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { TargetSummary } from "../types"

interface TargetSelectProps {
  id?: string
  targets: TargetSummary[]
  value: number
  onChange: (targetId: number) => void
  size?: "sm" | "default"
  className?: string
}

export function TargetSelect({
  id,
  targets,
  value,
  onChange,
  size = "default",
  className,
}: TargetSelectProps) {
  const selected = targets.find((t) => t.id === value)

  return (
    <Select
      value={String(value)}
      onValueChange={(next) => {
        if (next) onChange(Number(next))
      }}
    >
      <SelectTrigger
        id={id}
        size={size}
        className={cn("bg-background font-mono text-xs", className)}
      >
        <SelectValue>
          {selected ? (
            <span className="flex items-center gap-2 truncate">
              <span
                aria-hidden="true"
                className={cn(
                  "size-1.5 shrink-0 rounded-full",
                  selected.status === "online"
                    ? "bg-teal-600 dark:bg-teal-400"
                    : selected.status === "waiting"
                      ? "bg-sky-500"
                      : "bg-destructive",
                )}
              />
              <span className="truncate">{selected.name}</span>
              <span className="font-sans text-[11px] text-muted-foreground">
                {selected.mode}
              </span>
            </span>
          ) : (
            "Select target"
          )}
        </SelectValue>
      </SelectTrigger>

      <SelectContent align="start">
        <SelectGroup>
          {targets.map((target) => (
            <SelectItem key={target.id} value={String(target.id)}>
              <span className="flex items-center gap-2">
                <span
                  aria-hidden="true"
                  className={cn(
                    "size-1.5 shrink-0 rounded-full",
                    target.status === "online"
                      ? "bg-teal-600 dark:bg-teal-400"
                      : target.status === "waiting"
                        ? "bg-sky-500"
                        : "bg-destructive",
                  )}
                />
                <span className="font-mono text-xs">{target.name}</span>
                <span className="text-[11px] text-muted-foreground">
                  {target.mode}
                  {target.status === "online" ? "" : ` · ${target.status}`}
                </span>
              </span>
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
}
