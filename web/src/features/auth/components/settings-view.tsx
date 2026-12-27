import { useEffect, useState, type FormEvent, type ReactNode } from "react"
import { Link, useNavigate, useSearchParams } from "react-router"
import {
  ArrowLeft,
  Check,
  KeyRound,
  LoaderCircle,
  LogOut,
  Package,
  Shield,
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
  return new Date(iso).toLocaleString()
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

  const navItems: {
    id: SettingsTab
    label: string
    hint: string
    icon: typeof Package
    badge?: number
  }[] = [
    ...(hasRegistries
      ? [
          {
            id: "registries" as const,
            label: "Registries",
            hint: "Private image pull auth",
            icon: Package,
          },
        ]
      : []),
    {
      id: "sessions",
      label: "Online sessions",
      hint: "Active logins & instant revoke",
      icon: Shield,
      badge: loadingSessions ? undefined : sessions.length,
    },
    {
      id: "security",
      label: "Password",
      hint: "Owner account credentials",
      icon: KeyRound,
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
    <div className="flex h-full min-h-0 w-full flex-col overflow-hidden bg-background md:flex-row">
      {/* Left navigation rail */}
      <aside
        aria-label="Settings navigation"
        className="flex shrink-0 flex-col border-b border-border bg-muted/20 md:h-full md:w-60 md:border-r md:border-b-0 xl:w-64"
      >
        <div className="shrink-0 space-y-2 border-b border-border/60 px-4 py-3.5">
          <Link
            to="/projects"
            className="inline-flex items-center gap-1.5 text-xs text-muted-foreground transition-colors hover:text-foreground"
          >
            <ArrowLeft className="size-3.5" />
            Projects
          </Link>
          <div>
            <h1 className="text-base font-semibold tracking-tight">Settings</h1>
            <p className="text-xs text-muted-foreground">
              Registries, sessions &amp; security
            </p>
          </div>
        </div>

        <nav className="flex gap-1 overflow-x-auto p-2.5 md:flex-1 md:flex-col md:overflow-x-visible md:overflow-y-auto md:p-3">
          {navItems.map((item) => {
            const Icon = item.icon
            const isActive = activeTab === item.id
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => selectTab(item.id)}
                className={cn(
                  "flex shrink-0 cursor-pointer items-center gap-2.5 rounded-lg border px-3 py-2 text-left transition-colors md:w-full",
                  isActive
                    ? "border-border bg-background text-foreground shadow-2xs"
                    : "border-transparent text-foreground/80 hover:bg-background/60 hover:text-foreground",
                )}
              >
                <Icon
                  className={cn(
                    "size-4 shrink-0",
                    isActive ? "text-foreground" : "text-muted-foreground",
                  )}
                />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-sm font-medium">
                      {item.label}
                    </span>
                    {item.badge !== undefined ? (
                      <span className="rounded-full bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
                        {item.badge}
                      </span>
                    ) : null}
                  </div>
                  <div className="hidden truncate text-xs text-muted-foreground md:block">
                    {item.hint}
                  </div>
                </div>
              </button>
            )
          })}
        </nav>
      </aside>

      {/* Right content panel */}
      <main className="min-h-0 min-w-0 flex-1 overflow-y-auto bg-background">
        <div className="mx-auto max-w-3xl px-6 py-7 sm:px-8">
          {activeTab === "registries" && registriesSlot ? (
            registriesSlot
          ) : null}

          {activeTab === "sessions" ? (
            <section className="space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <h2 className="text-base font-semibold">Online sessions</h2>
                  <p className="text-xs text-muted-foreground">
                    Revoking a session deletes it from the database immediately
                    and closes any active log streams.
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
                    Revoke other sessions ({otherCount})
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
                <ul className="divide-y divide-border border-y border-border">
                  {sessions.map((session) => (
                    <li
                      key={session.id}
                      className="flex flex-wrap items-center justify-between gap-3 py-3.5 text-sm"
                    >
                      <div className="space-y-0.5">
                        <div className="flex items-center gap-2">
                          <Shield className="size-4 text-muted-foreground" />
                          <span className="font-mono font-medium">
                            Session #{session.id}
                          </span>
                          {session.is_current ? (
                            <span className="rounded-full border border-teal-600/20 bg-teal-600/10 px-2 py-0.5 text-xs font-medium text-teal-700 dark:text-teal-300">
                              Current session
                            </span>
                          ) : null}
                        </div>
                        <div className="pl-6 text-xs text-muted-foreground">
                          Signed in {formatDateTime(session.created_at)} ·
                          Expires {formatDateTime(session.expires_at)}
                        </div>
                      </div>

                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={busySessionId !== null}
                        onClick={() => handleRevoke(session)}
                      >
                        {busySessionId === session.id
                          ? "Revoking..."
                          : session.is_current
                            ? "Sign out"
                            : "Revoke"}
                      </Button>
                    </li>
                  ))}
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
      </main>
    </div>
  )
}
