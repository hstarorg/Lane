import { useState } from "react"
import { NavLink, Outlet, useLoaderData, useNavigate } from "react-router"
import { ChevronDown, Layers, LogOut, Server, Settings } from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
import { LanguageToggle } from "@/components/language-toggle"
import { ThemeToggle } from "@/components/theme-toggle"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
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
  const { t } = useTranslation()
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

  const utilityLinkClass = ({ isActive }: { isActive: boolean }) =>
    cn(
      "inline-flex h-8 items-center gap-1.5 rounded-lg px-2 text-xs font-medium transition-colors",
      isActive
        ? "bg-muted text-foreground"
        : "text-muted-foreground/80 hover:bg-muted/50 hover:text-foreground",
    )

  return (
    <header className="h-14 shrink-0 border-b border-border bg-background">
      <div className="flex h-full w-full items-center justify-between gap-4 px-5">
        <div className="flex min-w-0 items-center gap-5">
          <div className="flex shrink-0 items-center gap-2.5">
            <NavLink
              to="/projects"
              className="flex items-center gap-2.5 text-base font-semibold tracking-tight"
            >
              <LaneMark className="size-6" />
              <span>Lane</span>
            </NavLink>
            {version ? (
              <span className="hidden font-mono text-xs text-muted-foreground md:inline">
                {version}
              </span>
            ) : null}
          </div>

          <nav aria-label={t("nav.primary")} className="flex items-center gap-1">
            <NavLink
              to="/projects"
              className={({ isActive }) =>
                cn(
                  "inline-flex h-8 items-center gap-2 rounded-lg px-2.5 text-sm font-medium transition-colors",
                  isActive
                    ? "bg-muted text-foreground"
                    : "text-muted-foreground hover:bg-muted/50 hover:text-foreground",
                )
              }
            >
              <Layers className="size-4" />
              <span>{t("nav.projects")}</span>
            </NavLink>
          </nav>
        </div>

        <div className="flex shrink-0 items-center gap-1">
          <NavLink
            to="/targets"
            title={t("nav.targets")}
            className={utilityLinkClass}
          >
            <Server className="size-3.5" />
            <span className="hidden sm:inline">{t("nav.targets")}</span>
            <span className="hidden font-mono text-[11px] text-muted-foreground/75 md:inline">
              {onlineCount}/{targets.length}
            </span>
            {hasOffline ? (
              <span
                aria-label={t("nav.offlineTarget")}
                className="size-1.5 rounded-full bg-destructive"
              />
            ) : null}
          </NavLink>

          <NavLink
            to="/settings"
            title={t("nav.settings")}
            className={utilityLinkClass}
          >
            <Settings className="size-3.5" />
            <span className="hidden sm:inline">{t("nav.settings")}</span>
          </NavLink>

          <span aria-hidden="true" className="mx-1 h-4 w-px bg-border" />

          <LanguageToggle />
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
            <DropdownMenuContent align="end" className="w-40">
              <DropdownMenuItem
                disabled={signingOut}
                onClick={handleSignOut}
              >
                <LogOut className="size-4" />
                {t("nav.signOut")}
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
