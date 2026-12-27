import { useRouteError } from "react-router"
import { Button } from "@/components/ui/button"

export function RouteErrorBoundary() {
  const err = useRouteError()
  const message =
    err instanceof Error ? err.message : "Could not reach the Lane server."

  return (
    <main className="mx-auto flex min-h-svh max-w-md flex-col justify-center gap-4 px-6 py-12">
      <div className="space-y-1.5">
        <h1 className="text-xl font-semibold tracking-tight">
          Unable to load Lane
        </h1>
        <p className="text-sm text-muted-foreground">{message}</p>
      </div>
      <div>
        <Button
          variant="outline"
          size="sm"
          onClick={() => window.location.reload()}
        >
          Retry
        </Button>
      </div>
    </main>
  )
}
