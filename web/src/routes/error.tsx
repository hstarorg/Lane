import { useRouteError } from "react-router"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"

export function RouteErrorBoundary() {
  const { t } = useTranslation()
  const err = useRouteError()
  const message =
    err instanceof Error ? err.message : t("errors.serverUnreachable")

  return (
    <main className="mx-auto flex min-h-svh max-w-md flex-col justify-center gap-4 px-6 py-12">
      <div className="space-y-1.5">
        <h1 className="text-xl font-semibold tracking-tight">
          {t("errors.unableToLoad")}
        </h1>
        <p className="text-sm text-muted-foreground">{message}</p>
      </div>
      <div>
        <Button
          variant="outline"
          size="sm"
          onClick={() => window.location.reload()}
        >
          {t("common.retry")}
        </Button>
      </div>
    </main>
  )
}
