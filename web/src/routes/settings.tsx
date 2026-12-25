import { Link } from "react-router"
import { ArrowLeft } from "lucide-react"

export function SettingsRoute() {
  return (
    <div className="h-full min-h-0 w-full overflow-y-auto bg-background">
      <div className="mx-auto max-w-4xl space-y-6 px-6 py-8">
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
            Online session management and password settings UI will be added
            next.
          </p>
        </div>
      </div>
    </div>
  )
}
