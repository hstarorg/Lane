import { cn } from "cn"
import { useTranslation } from "react-i18next"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { targetStatusDotClass } from "@/features/target/types"
import type { TargetSummary } from "../types"

interface TargetSelectProps {
  id?: string
  targets: TargetSummary[]
  value: number | null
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
  const { t } = useTranslation()
  const selected = targets.find((item) => item.id === value)

  return (
    <Select
      value={value === null ? null : String(value)}
      onValueChange={(next) => {
        if (next) onChange(Number(next))
      }}
    >
      <SelectTrigger
        id={id}
        size={size}
        className={cn("bg-background font-mono text-sm", className)}
      >
        <SelectValue>
          {selected ? (
            <span className="flex items-center gap-2 truncate">
              <span
                aria-hidden="true"
                className={cn(
                  "size-1.5 shrink-0 rounded-full",
                  targetStatusDotClass(selected.status),
                )}
              />
              <span className="truncate">{selected.name}</span>
              <span className="font-sans text-xs text-muted-foreground">
                {selected.mode}
              </span>
            </span>
          ) : (
            t("projects.selectTarget")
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
                    targetStatusDotClass(target.status),
                  )}
                />
                <span className="font-mono text-sm">{target.name}</span>
                <span className="text-xs text-muted-foreground">
                  {target.mode}
                  {target.status === "online"
                    ? ""
                    : ` · ${t(`targets.status.${target.status}`)}`}
                </span>
              </span>
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
}
