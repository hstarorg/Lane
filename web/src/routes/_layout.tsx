import { useState } from "react"
import { NavLink, Outlet, useLoaderData, useNavigate } from "react-router"
import { ChevronDown, LogOut, Server, Settings } from "lucide-react"
import { cn } from "cn"
import { ThemeToggle } from "@/components/theme-toggle"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { logout } from "@/features/auth/api"
import { LaneMark } from "@/features/auth/components/auth-shell"
import type { ProtectedLoaderData } from "@/features/auth/loaders"
import { ProjectStoreProvider } from "@/features/project/store"
import { useProjectStore } from "@/features/project/store-context"

function AppHeader({
  username,
  version,
}: {
  username: string
  version?: string
}) {
  const navigate = useNavigate()
  const { targets } = useProjectStore()
  const [signingOut, setSigningOut] = useState(false)

  const onlineCount = targets.filter((t) => t.status === "online").length
  const hasOffline = targets.some((t) => t.status === "offline")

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
    <header className="h-14 shrink-0 border-b border-border bg-background">
      <div className="flex h-full w-full items-center justify-between gap-4 px-5">
        <div className="flex items-center gap-3">
          <NavLink
            to="/projects"
            className="flex items-center gap-2.5 text-base font-semibold tracking-tight"
          >
            <LaneMark className="size-6" />
            <span>Lane</span>
          </NavLink>
          {version ? (
            <span className="hidden font-mono text-xs text-muted-foreground sm:inline">
              {version}
            </span>
          ) : null}
        </div>

        <div className="flex items-center gap-2">
          <NavLink
            to="/targets"
            className={({ isActive }) =>
              cn(
                "inline-flex h-8 items-center gap-2 rounded-lg px-2.5 text-sm font-medium transition-colors",
                isActive
                  ? "bg-muted text-foreground"
                  : "text-muted-foreground hover:bg-muted/50 hover:text-foreground",
              )
            }
          >
            <Server className="size-4" />
            <span>Targets</span>
            <span className="font-mono text-xs text-muted-foreground">
              {onlineCount}/{targets.length}
            </span>
            {hasOffline ? (
              <span
                aria-label="Offline target"
                className="size-1.5 rounded-full bg-destructive"
              />
            ) : null}
          </NavLink>

          <ThemeToggle />

          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="gap-1.5 text-sm font-medium"
                />
              }
            >
              <span>{username}</span>
              <ChevronDown className="size-3.5 text-muted-foreground" />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              <DropdownMenuItem onClick={() => navigate("/settings")}>
                <Settings className="size-4" />
                Settings
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                disabled={signingOut}
                onClick={handleSignOut}
              >
                <LogOut className="size-4" />
                Sign out
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
    </header>
  )
}

export function AppLayout() {
  const { user, info } = useLoaderData<ProtectedLoaderData>()

  return (
    <ProjectStoreProvider>
      <div className="flex h-svh w-full flex-col overflow-hidden bg-background text-foreground">
        <AppHeader username={user.username} version={info?.version} />
        <div className="flex min-h-0 flex-1 overflow-hidden">
          <Outlet />
        </div>
      </div>
    </ProjectStoreProvider>
  )
}
