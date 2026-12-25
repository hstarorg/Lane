import { useState } from "react"
import { NavLink, Outlet, useLoaderData, useNavigate } from "react-router"
import { FolderKanban, LogOut, Server, Shield } from "lucide-react"
import { cn } from "cn"
import { ThemeToggle } from "@/components/theme-toggle"
import { Button } from "@/components/ui/button"
import { logout } from "@/features/auth/api"
import { LaneMark } from "@/features/auth/components/auth-shell"
import type { ProtectedLoaderData } from "@/features/auth/loaders"
import { ProjectStoreProvider } from "@/features/project/store"

const NAV_ITEMS = [
  { to: "/projects", label: "Projects", icon: FolderKanban },
  { to: "/targets", label: "Targets", icon: Server },
  { to: "/settings", label: "Settings", icon: Shield },
] as const

export function AppLayout() {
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
    <ProjectStoreProvider>
      <div className="flex h-svh w-full flex-col overflow-hidden bg-background text-foreground">
        <header className="h-14 shrink-0 border-b border-border bg-background">
          <div className="flex h-full w-full items-center justify-between gap-4 px-5">
            <div className="flex items-center gap-6">
              <NavLink
                to="/projects"
                className="flex items-center gap-2.5 text-base font-semibold tracking-tight"
              >
                <LaneMark className="size-6" />
                <span>Lane</span>
              </NavLink>

              <nav aria-label="Main navigation" className="flex items-center gap-1">
                {NAV_ITEMS.map((item) => {
                  const Icon = item.icon
                  return (
                    <NavLink
                      key={item.to}
                      to={item.to}
                      className={({ isActive }) =>
                        cn(
                          "inline-flex items-center gap-2 rounded-md px-3 py-1.5 text-sm font-medium transition-colors",
                          isActive
                            ? "bg-muted text-foreground"
                            : "text-muted-foreground hover:bg-muted/50 hover:text-foreground",
                        )
                      }
                    >
                      <Icon className="size-4" />
                      <span>{item.label}</span>
                    </NavLink>
                  )
                })}
              </nav>
            </div>

            <div className="flex items-center gap-2.5">
              {info?.version ? (
                <span className="hidden font-mono text-xs text-muted-foreground md:inline">
                  {info.version}
                </span>
              ) : null}
              <ThemeToggle />
              <span className="hidden text-sm font-medium text-muted-foreground sm:inline">
                {user.username}
              </span>
              <Button
                variant="ghost"
                size="sm"
                onClick={handleSignOut}
                disabled={signingOut}
              >
                <LogOut className="size-4" />
                Sign out
              </Button>
            </div>
          </div>
        </header>

        <div className="flex min-h-0 flex-1 overflow-hidden">
          <Outlet />
        </div>
      </div>
    </ProjectStoreProvider>
  )
}
