import { useEffect, useState, type FormEvent, type ReactNode } from "react"
import { useNavigate, useSearchParams } from "react-router"
import {
  Check,
  Clock,
  Globe,
  KeyRound,
  LoaderCircle,
  LogOut,
  MapPin,
  Monitor,
  Package,
  Shield,
  Smartphone,
  Tablet,
} from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  changePassword,
  listSessions,
  revokeOtherSessions,
  revokeSession,
  type SessionItem,
} from "../api"

type SettingsTab = "registries" | "sessions" | "security"

function formatDateTime(iso: string, locale: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return new Intl.DateTimeFormat(locale, {
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  }).format(date)
}

function SessionDeviceIcon({ deviceType }: { deviceType: string }) {
  switch (deviceType) {
    case "desktop":
      return <Monitor className="size-4 shrink-0 text-muted-foreground" />
    case "mobile":
      return <Smartphone className="size-4 shrink-0 text-muted-foreground" />
    case "tablet":
      return <Tablet className="size-4 shrink-0 text-muted-foreground" />
    default:
      return <Shield className="size-4 shrink-0 text-muted-foreground" />
  }
}

function parseTab(raw: string | null, hasRegistries: boolean): SettingsTab {
  if (raw === "sessions" || raw === "security") return raw
  if (raw === "registries" && hasRegistries) return "registries"
  return hasRegistries ? "registries" : "sessions"
}

export function SettingsView({
  registriesSlot,
}: {
  registriesSlot?: ReactNode
} = {}) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const hasRegistries = Boolean(registriesSlot)
  const activeTab = parseTab(searchParams.get("tab"), hasRegistries)

  const [now, setNow] = useState(Date.now)
  const [sessions, setSessions] = useState<SessionItem[]>([])
  const [loadingSessions, setLoadingSessions] = useState(true)
  const [sessionsError, setSessionsError] = useState<string | null>(null)
  const [busySessionId, setBusySessionId] = useState<number | "others" | null>(
    null,
  )
  const [notice, setNotice] = useState<string | null>(null)

  const [currentPassword, setCurrentPassword] = useState("")
  const [newPassword, setNewPassword] = useState("")
  const [confirmPassword, setConfirmPassword] = useState("")
  const [pwError, setPwError] = useState<string | null>(null)
  const [savingPw, setSavingPw] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    listSessions(controller.signal)
      .then((items) => {
        setNow(Date.now())
        setSessions(items)
        setSessionsError(null)
      })
      .catch((err: unknown) => {
        if (err instanceof DOMException && err.name === "AbortError") return
        setSessionsError(
          err instanceof Error ? err.message : t("settings.errLoadSessions"),
        )
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoadingSessions(false)
        }
      })
    return () => controller.abort()
  }, [t])

  function selectTab(tab: SettingsTab) {
    setSearchParams({ tab }, { replace: true })
  }

  function formatLastSeen(iso: string): string {
    const diffSec = Math.max(
      0,
      Math.floor((now - new Date(iso).getTime()) / 1000),
    )
    if (diffSec < 60) return t("common.aFewSecondsAgo")
    const mins = Math.floor(diffSec / 60)
    if (mins < 60) {
      return mins === 1
        ? t("common.oneMinuteAgo")
        : t("common.manyMinutesAgo", { count: mins })
    }
    const hours = Math.floor(mins / 60)
    if (hours < 24) {
      return hours === 1
        ? t("common.oneHourAgo")
        : t("common.manyHoursAgo", { count: hours })
    }
    const days = Math.floor(hours / 24)
    return days === 1
      ? t("common.oneDayAgo")
      : t("common.manyDaysAgo", { count: days })
  }

  function sessionTitle(session: SessionItem): string {
    const parts = [session.device, session.os].filter(Boolean)
    if (parts.length > 0) return parts.join(" · ")
    return t("settings.sessionFallback", { id: session.id })
  }

  const otherCount = sessions.filter((s) => !s.is_current).length

  const navGroups: {
    label: string
    items: {
      id: SettingsTab
      label: string
      icon: typeof Package
      badge?: number
    }[]
  }[] = [
    ...(hasRegistries
      ? [
          {
            label: t("settings.groupDeployment"),
            items: [
              {
                id: "registries" as const,
                label: t("settings.tabRegistries"),
                icon: Package,
              },
            ],
          },
        ]
      : []),
    {
      label: t("settings.groupAccount"),
      items: [
        {
          id: "sessions",
          label: t("settings.tabSessions"),
          icon: Shield,
          badge: loadingSessions ? undefined : sessions.length,
        },
        {
          id: "security",
          label: t("settings.tabPassword"),
          icon: KeyRound,
        },
      ],
    },
  ]

  async function handleRevoke(session: SessionItem) {
    setBusySessionId(session.id)
    setSessionsError(null)
    try {
      await revokeSession(session.id)
      if (session.is_current) {
        await navigate("/login", { replace: true })
        return
      }
      setSessions((prev) => prev.filter((s) => s.id !== session.id))
      setNotice(t("settings.sessionRevoked", { id: session.id }))
    } catch (err) {
      setSessionsError(
        err instanceof Error ? err.message : t("settings.errRevokeSession"),
      )
    } finally {
      setBusySessionId(null)
    }
  }

  async function handleRevokeOthers() {
    setBusySessionId("others")
    setSessionsError(null)
    try {
      const res = await revokeOtherSessions()
      setSessions((prev) => prev.filter((s) => s.is_current))
      setNotice(
        res.revoked === 1
          ? t("settings.otherSessionsRevokedOne")
          : t("settings.otherSessionsRevokedMany", { count: res.revoked }),
      )
    } catch (err) {
      setSessionsError(
        err instanceof Error ? err.message : t("settings.errRevokeOthers"),
      )
    } finally {
      setBusySessionId(null)
    }
  }

  async function handlePasswordSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setPwError(null)
    if (!currentPassword) {
      setPwError(t("settings.errCurrentPassword"))
      return
    }
    if (newPassword.length < 8) {
      setPwError(t("settings.errNewPasswordMin"))
      return
    }
    if (newPassword !== confirmPassword) {
      setPwError(t("settings.errNewPasswordsMismatch"))
      return
    }
    setSavingPw(true)
    try {
      await changePassword({
        current_password: currentPassword,
        new_password: newPassword,
      })
      await navigate("/login", { replace: true })
    } catch (err) {
      setPwError(
        err instanceof Error ? err.message : t("settings.errUpdatePassword"),
      )
    } finally {
      setSavingPw(false)
    }
  }

  return (
    <div className="h-full min-h-0 w-full overflow-y-auto bg-background">
      <div className="mx-auto max-w-5xl px-6 py-8">
        {/* Page Header */}
        <div className="border-b border-border pb-5">
          <div className="space-y-1">
            <h1 className="text-xl font-semibold tracking-tight">
              {t("settings.title")}
            </h1>
            <p className="text-sm text-muted-foreground">
              {t("settings.subtitle")}
            </p>
          </div>
        </div>

        {/* Centered Two-Column Body */}
        <div className="mt-6 flex flex-col gap-8 md:flex-row">
          <aside
            aria-label={t("settings.navAria")}
            className="shrink-0 md:w-56"
          >
            <nav className="flex gap-1 overflow-x-auto pb-1 md:flex-col md:gap-4 md:overflow-visible md:pb-0">
              {navGroups.map((group) => (
                <div
                  key={group.label}
                  className="flex items-center gap-1 md:flex-col md:items-stretch md:gap-0.5"
                >
                  <div className="hidden px-3 pb-1 text-[11px] font-medium tracking-wide text-muted-foreground/70 uppercase md:block">
                    {group.label}
                  </div>
                  {group.items.map((item) => {
                    const Icon = item.icon
                    const isActive = activeTab === item.id
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => selectTab(item.id)}
                        className={cn(
                          "flex shrink-0 cursor-pointer items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm transition-colors md:w-full",
                          isActive
                            ? "bg-muted font-medium text-foreground"
                            : "text-muted-foreground hover:bg-muted/50 hover:text-foreground",
                        )}
                      >
                        <Icon className="size-4 shrink-0" />
                        <span className="min-w-0 flex-1 truncate">
                          {item.label}
                        </span>
                        {item.badge !== undefined ? (
                          <span className="font-mono text-[11px] text-muted-foreground/80">
                            {item.badge}
                          </span>
                        ) : null}
                      </button>
                    )
                  })}
                </div>
              ))}
            </nav>
          </aside>

          <div className="min-w-0 flex-1">
            {activeTab === "registries" && registriesSlot
              ? registriesSlot
              : null}

            {activeTab === "sessions" ? (
              <section className="space-y-4">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="space-y-1">
                    <h2 className="text-base font-semibold">
                      {t("settings.sessionsTitle")}
                    </h2>
                    <p className="text-xs text-muted-foreground">
                      {t("settings.sessionsDesc")}
                    </p>
                  </div>
                  {otherCount > 0 ? (
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={busySessionId !== null}
                      onClick={handleRevokeOthers}
                    >
                      <LogOut className="size-3.5" />
                      {t("settings.revokeOthers", { count: otherCount })}
                    </Button>
                  ) : null}
                </div>

                {notice ? (
                  <div
                    role="status"
                    className="flex items-center justify-between gap-3 rounded-lg border border-teal-600/20 bg-teal-600/10 px-4 py-2 text-sm text-teal-800 dark:text-teal-200"
                  >
                    <div className="flex items-center gap-2">
                      <Check className="size-4 shrink-0" />
                      <span>{notice}</span>
                    </div>
                    <button
                      type="button"
                      onClick={() => setNotice(null)}
                      className="text-xs underline underline-offset-2 opacity-80 hover:opacity-100"
                    >
                      {t("common.dismiss")}
                    </button>
                  </div>
                ) : null}

                {sessionsError ? (
                  <div
                    role="alert"
                    className="rounded-lg border border-destructive/30 bg-destructive/5 px-3.5 py-2.5 text-sm text-destructive"
                  >
                    {sessionsError}
                  </div>
                ) : null}

                {loadingSessions ? (
                  <div className="flex items-center gap-2 border-y border-border py-6 text-sm text-muted-foreground">
                    <LoaderCircle className="size-4 animate-spin" />
                    {t("settings.loadingSessions")}
                  </div>
                ) : sessions.length === 0 ? (
                  <p className="border-y border-border py-6 text-sm text-muted-foreground">
                    {t("settings.noSessions")}
                  </p>
                ) : (
                  <ul className="space-y-3">
                    {sessions.map((session) => {
                      const hasBrowserOrIP = Boolean(
                        session.browser || session.ip,
                      )
                      return (
                        <li
                          key={session.id}
                          className="overflow-hidden rounded-xl border border-border bg-background"
                        >
                          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border/70 bg-muted/20 px-4 py-3">
                            <div className="flex min-w-0 items-center gap-2.5 text-sm font-medium text-foreground">
                              <SessionDeviceIcon
                                deviceType={session.device_type}
                              />
                              <span className="truncate">
                                {sessionTitle(session)}
                              </span>
                            </div>

                            <div className="flex items-center gap-2">
                              {session.is_current ? (
                                <span className="rounded-full bg-foreground px-2.5 py-0.5 text-xs font-medium text-background">
                                  {t("settings.currentSession")}
                                </span>
                              ) : null}
                              <Button
                                type="button"
                                variant={
                                  session.is_current ? "ghost" : "outline"
                                }
                                size="sm"
                                disabled={busySessionId !== null}
                                onClick={() => handleRevoke(session)}
                                className="h-7 px-2.5 text-xs"
                              >
                                {busySessionId === session.id
                                  ? t("settings.revoking")
                                  : session.is_current
                                    ? t("nav.signOut")
                                    : t("settings.revoke")}
                              </Button>
                            </div>
                          </div>

                          <div className="space-y-2 px-4 py-3.5 text-xs text-muted-foreground">
                            {hasBrowserOrIP ? (
                              <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                                <Globe className="size-3.5 shrink-0 text-muted-foreground/80" />
                                {session.browser ? (
                                  <span>
                                    {t("settings.browser")}{" "}
                                    <span className="text-foreground/90">
                                      {session.browser}
                                    </span>
                                  </span>
                                ) : null}
                                {session.browser && session.ip ? (
                                  <span aria-hidden="true">·</span>
                                ) : null}
                                {session.ip ? (
                                  <span>
                                    {t("settings.ipAddress")}{" "}
                                    <span className="font-mono text-foreground/90">
                                      {session.ip}
                                    </span>
                                  </span>
                                ) : null}
                              </div>
                            ) : null}

                            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                              <Clock className="size-3.5 shrink-0 text-muted-foreground/80" />
                              <span>
                                {t("settings.loginAt")}{" "}
                                <span className="text-foreground/90">
                                  {formatDateTime(
                                    session.created_at,
                                    i18n.language,
                                  )}
                                </span>
                              </span>
                              <span aria-hidden="true">·</span>
                              <span>
                                {t("settings.lastSeen")}{" "}
                                <span className="text-foreground/90">
                                  {formatLastSeen(
                                    session.last_seen_at || session.created_at,
                                  )}
                                </span>
                              </span>
                            </div>

                            {session.location ? (
                              <div className="flex items-center gap-2">
                                <MapPin className="size-3.5 shrink-0 text-muted-foreground/80" />
                                <span>
                                  {t("settings.location")}{" "}
                                  <span className="text-foreground/90">
                                    {session.location}
                                  </span>
                                </span>
                              </div>
                            ) : null}
                          </div>
                        </li>
                      )
                    })}
                  </ul>
                )}
              </section>
            ) : null}

            {activeTab === "security" ? (
              <section className="max-w-md space-y-4">
                <div className="space-y-1">
                  <h2 className="text-base font-semibold">
                    {t("settings.passwordTitle")}
                  </h2>
                  <p className="text-xs text-muted-foreground">
                    {t("settings.passwordDesc")}
                  </p>
                </div>

                <form
                  onSubmit={handlePasswordSubmit}
                  className="space-y-4"
                  noValidate
                >
                  <div className="space-y-1.5">
                    <Label htmlFor="current-password">
                      {t("settings.currentPassword")}
                    </Label>
                    <Input
                      id="current-password"
                      type="password"
                      autoComplete="current-password"
                      value={currentPassword}
                      onChange={(e) => setCurrentPassword(e.target.value)}
                      disabled={savingPw}
                      className="h-9"
                    />
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="new-password">
                      {t("settings.newPassword")}
                    </Label>
                    <Input
                      id="new-password"
                      type="password"
                      autoComplete="new-password"
                      placeholder={t("auth.passwordMinPlaceholder")}
                      value={newPassword}
                      onChange={(e) => setNewPassword(e.target.value)}
                      disabled={savingPw}
                      className="h-9"
                    />
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="confirm-new-password">
                      {t("settings.confirmNewPassword")}
                    </Label>
                    <Input
                      id="confirm-new-password"
                      type="password"
                      autoComplete="new-password"
                      value={confirmPassword}
                      onChange={(e) => setConfirmPassword(e.target.value)}
                      disabled={savingPw}
                      className="h-9"
                    />
                  </div>

                  {pwError ? (
                    <div
                      role="alert"
                      className="rounded-lg border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive"
                    >
                      {pwError}
                    </div>
                  ) : null}

                  <Button type="submit" disabled={savingPw}>
                    {savingPw
                      ? t("settings.updatingPassword")
                      : t("settings.updatePassword")}
                  </Button>
                </form>
              </section>
            ) : null}
          </div>
        </div>
      </div>
    </div>
  )
}
