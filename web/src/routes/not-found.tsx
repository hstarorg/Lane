import { Link } from "react-router"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"

export function NotFoundRoute() {
  const { t } = useTranslation()
  return (
    <main className="mx-auto flex min-h-svh max-w-xl flex-col justify-center gap-4 px-6 py-12">
      <div className="space-y-1">
        <h1 className="text-2xl font-semibold tracking-tight">
          {t("errors.notFoundTitle")}
        </h1>
        <p className="text-sm text-muted-foreground">
          {t("errors.notFoundDesc")}
        </p>
      </div>
      <div>
        <Button nativeButton={false} render={<Link to="/" />} variant="outline" size="sm">
          {t("errors.backToHome")}
        </Button>
      </div>
    </main>
  )
}
