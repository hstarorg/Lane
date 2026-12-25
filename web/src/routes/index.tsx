import { useState } from "react"
import { useLoaderData, useNavigate } from "react-router"
import { LogOut } from "lucide-react"
import { Button } from "@/components/ui/button"
import { logout } from "@/features/auth/api"
import { LaneMark } from "@/features/auth/components/auth-shell"
import type { ProtectedLoaderData } from "@/features/auth/loaders"

export function IndexRoute() {
  const { user, info } = useLoaderData<ProtectedLoaderData>()
  const navigate = useNavigate()
  const [signingOut, setSigningOut] = useState(false)

  async function handleSignOut() {
    setSigningOut(true)
    try {
      await logout()
      await navigate("/login", { replace: true })
    } finally {
      setSigningOut(false)
    }
  }

  return (
    <div className="min-h-svh bg-background text-foreground">
      <header className="border-b border-border">
        <div className="mx-auto flex h-14 max-w-5xl items-center justify-between px-6">
          <div className="flex items-center gap-2.5">
            <LaneMark className="size-6" />
            <span className="text-sm font-semibold tracking-tight">Lane</span>
          </div>
          <div className="flex items-center gap-3">
            <span className="text-sm text-muted-foreground">{user.username}</span>
            <Button
              variant="outline"
              size="sm"
              onClick={handleSignOut}
              disabled={signingOut}
            >
              <LogOut className="size-3.5" />
              Sign out
            </Button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-5xl px-6 py-12">
        <div className="max-w-lg space-y-6">
          <div className="space-y-1.5">
            <h1 className="text-2xl font-semibold tracking-tight">
              Signed in as {user.username}
            </h1>
            <p className="text-sm text-muted-foreground">
              Your Lane control plane is initialized and your session is active.
            </p>
          </div>

          <dl className="grid grid-cols-2 gap-4 rounded-lg border border-border bg-card p-4 text-sm">
            <div>
              <dt className="text-xs text-muted-foreground">Service</dt>
              <dd className="mt-0.5 font-mono">{info?.name ?? "lane"}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Version</dt>
              <dd className="mt-0.5 font-mono">{info?.version ?? "unknown"}</dd>
            </div>
          </dl>
        </div>
      </main>
    </div>
  )
}
