import { Link } from "react-router"
import { buttonVariants } from "@/components/ui/button"

export function NotFoundRoute() {
  return (
    <main className="mx-auto flex min-h-svh max-w-xl flex-col justify-center gap-4 px-6 py-12">
      <div className="space-y-1">
        <h1 className="text-2xl font-semibold tracking-tight">404 — Page not found</h1>
        <p className="text-sm text-muted-foreground">
          The page you requested does not exist.
        </p>
      </div>
      <div>
        <Link to="/" className={buttonVariants({ variant: "outline", size: "sm" })}>
          Back to home
        </Link>
      </div>
    </main>
  )
}
