import i18n from "@/i18n"

export function formatRelativeTime(iso: string): string {
  const diffMs = Date.now() - new Date(iso).getTime()
  const mins = Math.max(0, Math.floor(diffMs / 60_000))
  if (mins < 1) return i18n.t("common.justNow")
  if (mins < 60) return i18n.t("common.minutesAgo", { count: mins })
  const hours = Math.floor(mins / 60)
  if (hours < 24) return i18n.t("common.hoursAgo", { count: hours })
  const days = Math.floor(hours / 24)
  if (days < 30) return i18n.t("common.daysAgo", { count: days })
  return new Intl.DateTimeFormat(i18n.language).format(new Date(iso))
}

export function formatDuration(ms: number): string {
  if (ms <= 0) return "—"
  if (ms < 1000) return `${ms}ms`
  return `${(ms / 1000).toFixed(1)}s`
}
