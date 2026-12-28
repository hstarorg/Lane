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

function formatDateTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return date.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  })
}

function formatLastSeen(iso: string): string {
  const diffSec = Math.max(
    0,
    Math.floor((Date.now() - new Date(iso).getTime()) / 1000),
  )
  if (diffSec < 60) return "a few seconds ago"
  const mins = Math.floor(diffSec / 60)
  if (mins < 60) return mins === 1 ? "1 minute ago" : `${mins} minutes ago`
  const hours = Math.floor(mins / 60)
  if (hours < 24) return hours === 1 ? "1 hour ago" : `${hours} hours ago`
  const days = Math.floor(hours / 24)
  return days === 1 ? "1 day ago" : `${days} days ago`
}

function sessionTitle(session: SessionItem): string {
  const parts = [session.device, session.os].filter(Boolean)
  if (parts.length > 0) return parts.join(" · ")
  return `Session #${session.id}`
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
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const hasRegistries = Boolean(registriesSlot)
  const activeTab = parseTab(searchParams.get("tab"), hasRegistries)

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
        setSessions(items)
        setSessionsError(null)
      })
      .catch((err: unknown) => {
        if (err instanceof DOMException && err.name === "AbortError") return
        setSessionsError(
          err instanceof Error
            ? err.message
            : "Failed to load active sessions.",
        )
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoadingSessions(false)
        }
      })
    return () => controller.abort()
  }, [])

  function selectTab(tab: SettingsTab) {
    setSearchParams({ tab }, { replace: true })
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
            label: "Deployment",
            items: [
              {
                id: "registries" as const,
                label: "Registries",
                icon: Package,
              },
            ],
          },
        ]
      : []),
    {
      label: "Account",
      items: [
        {
          id: "sessions",
          label: "Active sessions",
          icon: Shield,
          badge: loadingSessions ? undefined : sessions.length,
        },
        {
          id: "security",
          label: "Password",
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
      setNotice(`Session #${session.id} revoked immediately.`)
    } catch (err) {
      setSessionsError(
        err instanceof Error ? err.message : "Failed to revoke session.",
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
        `Revoked ${res.revoked} other ${res.revoked === 1 ? "session" : "sessions"}.`,
      )
    } catch (err) {
      setSessionsError(
        err instanceof Error ? err.message : "Failed to revoke other sessions.",
      )
    } finally {
      setBusySessionId(null)
    }
  }

  async function handlePasswordSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setPwError(null)
    if (!currentPassword) {
      setPwError("Enter your current password.")
      return
    }
    if (newPassword.length < 8) {
      setPwError("New password must be at least 8 characters.")
      return
    }
    if (newPassword !== confirmPassword) {
      setPwError("New passwords do not match.")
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
        err instanceof Error ? err.message : "Could not update password.",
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
            <h1 className="text-xl font-semibold tracking-tight">Settings</h1>
            <p className="text-sm text-muted-foreground">
              Manage container registries, active sessions, and owner
              credentials.
            </p>
          </div>
        </div>

        {/* Centered Two-Column Body */}
        <div className="mt-6 flex flex-col gap-8 md:flex-row">
          <aside aria-label="Settings navigation" className="shrink-0 md:w-56">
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
                    <h2 className="text-base font-semibold">Active sessions</h2>
                    <p className="text-xs text-muted-foreground">
                      Active devices and sessions on your account. Revoking a
                      session signs it out immediately and closes active log
                      streams.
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
                      Revoke others ({otherCount})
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
                      Dismiss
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
                    Loading sessions...
                  </div>
                ) : sessions.length === 0 ? (
                  <p className="border-y border-border py-6 text-sm text-muted-foreground">
                    No active sessions found.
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
                                  Current Session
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
                                  ? "Revoking..."
                                  : session.is_current
                                    ? "Sign out"
                                    : "Revoke"}
                              </Button>
                            </div>
                          </div>

                          <div className="space-y-2 px-4 py-3.5 text-xs text-muted-foreground">
                            {hasBrowserOrIP ? (
                              <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                                <Globe className="size-3.5 shrink-0 text-muted-foreground/80" />
                                {session.browser ? (
                                  <span>
                                    Browser:{" "}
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
                                    IP address:{" "}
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
                                Login:{" "}
                                <span className="text-foreground/90">
                                  {formatDateTime(session.created_at)}
                                </span>
                              </span>
                              <span aria-hidden="true">·</span>
                              <span>
                                Last Seen:{" "}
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
                                  Location:{" "}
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
                  <h2 className="text-base font-semibold">Change password</h2>
                  <p className="text-xs text-muted-foreground">
                    Updating your password revokes all active sessions and
                    requires signing in again.
                  </p>
                </div>

                <form
                  onSubmit={handlePasswordSubmit}
                  className="space-y-4"
                  noValidate
                >
                  <div className="space-y-1.5">
                    <Label htmlFor="current-password">Current password</Label>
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
                    <Label htmlFor="new-password">New password</Label>
                    <Input
                      id="new-password"
                      type="password"
                      autoComplete="new-password"
                      placeholder="At least 8 characters"
                      value={newPassword}
                      onChange={(e) => setNewPassword(e.target.value)}
                      disabled={savingPw}
                      className="h-9"
                    />
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="confirm-new-password">
                      Confirm new password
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
                    {savingPw ? "Updating..." : "Update password"}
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
