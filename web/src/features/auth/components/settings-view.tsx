import { useEffect, useState, type FormEvent } from "react"
import { Link, useNavigate } from "react-router"
import { ArrowLeft, Check, LoaderCircle, LogOut, Shield } from "lucide-react"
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

function formatDateTime(iso: string): string {
  return new Date(iso).toLocaleString()
}

export function SettingsView() {
  const navigate = useNavigate()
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

  const otherCount = sessions.filter((s) => !s.is_current).length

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
      <div className="mx-auto max-w-4xl space-y-8 px-6 py-8">
        <Link
          to="/projects"
          className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"
        >
          <ArrowLeft className="size-4" />
          Projects
        </Link>

        <div className="space-y-1">
          <h1 className="text-xl font-semibold tracking-tight">Settings</h1>
          <p className="text-sm text-muted-foreground">
            Manage database-backed online sessions and owner credentials.
          </p>
        </div>

        {notice ? (
          <div
            role="status"
            className="flex items-center justify-between gap-3 rounded-lg border border-teal-600/20 bg-teal-600/10 px-4 py-2.5 text-sm text-teal-800 dark:text-teal-200"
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

        {/* Active Sessions */}
        <section className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-base font-semibold">Online sessions</h2>
              <p className="text-xs text-muted-foreground">
                Revoking a session deletes it from the database immediately and
                closes any active log streams.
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
                      Signed in {formatDateTime(session.created_at)} · Expires{" "}
                      {formatDateTime(session.expires_at)}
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

        {/* Change Password */}
        <section className="max-w-md space-y-4 border-t border-border pt-6">
          <div className="space-y-1">
            <h2 className="text-base font-semibold">Change password</h2>
            <p className="text-xs text-muted-foreground">
              Updating your password revokes all active sessions and requires
              signing in again.
            </p>
          </div>

          <form onSubmit={handlePasswordSubmit} className="space-y-4" noValidate>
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
              <Label htmlFor="confirm-new-password">Confirm new password</Label>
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
      </div>
    </div>
  )
}
