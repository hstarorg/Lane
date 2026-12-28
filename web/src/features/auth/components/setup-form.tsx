import { useState, type FormEvent } from "react"
import { useNavigate } from "react-router"
import { Eye, EyeOff, LoaderCircle } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { ApiError } from "@/lib/api"
import { setupOwner } from "../api"

const USERNAME_RE = /^[a-zA-Z0-9._-]+$/

export function SetupForm() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [confirmPassword, setConfirmPassword] = useState("")
  const [showPassword, setShowPassword] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setError(null)

    const cleanUser = username.trim()
    if (cleanUser.length < 2 || cleanUser.length > 32) {
      setError(t("auth.errUsernameLength"))
      return
    }
    if (!USERNAME_RE.test(cleanUser)) {
      setError(t("auth.errUsernameChars"))
      return
    }
    if (password.length < 8) {
      setError(t("auth.errPasswordMin"))
      return
    }
    if (password !== confirmPassword) {
      setError(t("auth.errPasswordsMismatch"))
      return
    }

    setSubmitting(true)
    try {
      await setupOwner({ username: cleanUser, password })
      await navigate("/", { replace: true })
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        await navigate("/login", { replace: true })
        return
      }
      setError(err instanceof Error ? err.message : t("auth.errSetupFailed"))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="space-y-6">
      <div className="space-y-1.5">
        <h1 className="text-2xl font-semibold tracking-tight">
          {t("auth.setupTitle")}
        </h1>
        <p className="text-sm text-muted-foreground">
          {t("auth.setupSubtitle")}
        </p>
      </div>

      <form onSubmit={handleSubmit} className="space-y-4" noValidate>
        <div className="space-y-1.5">
          <Label htmlFor="setup-username">{t("auth.username")}</Label>
          <Input
            id="setup-username"
            name="username"
            type="text"
            autoComplete="username"
            autoFocus
            required
            placeholder="admin"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            disabled={submitting}
            className="h-9"
          />
          <p className="text-xs text-muted-foreground">
            {t("auth.usernameHint")}
          </p>
        </div>

        <div className="space-y-1.5">
          <Label htmlFor="setup-password">{t("auth.password")}</Label>
          <div className="relative">
            <Input
              id="setup-password"
              name="password"
              type={showPassword ? "text" : "password"}
              autoComplete="new-password"
              required
              placeholder={t("auth.passwordMinPlaceholder")}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              disabled={submitting}
              className="h-9 pr-9"
            />
            <button
              type="button"
              onClick={() => setShowPassword((v) => !v)}
              aria-label={
                showPassword ? t("auth.hidePassword") : t("auth.showPassword")
              }
              className="absolute inset-y-0 right-0 flex items-center rounded-r-lg px-2.5 text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
            >
              {showPassword ? (
                <EyeOff className="size-4" />
              ) : (
                <Eye className="size-4" />
              )}
            </button>
          </div>
        </div>

        <div className="space-y-1.5">
          <Label htmlFor="setup-confirm-password">
            {t("auth.confirmPassword")}
          </Label>
          <Input
            id="setup-confirm-password"
            name="confirmPassword"
            type={showPassword ? "text" : "password"}
            autoComplete="new-password"
            required
            placeholder={t("auth.confirmPasswordPlaceholder")}
            value={confirmPassword}
            onChange={(e) => setConfirmPassword(e.target.value)}
            disabled={submitting}
            className="h-9"
          />
        </div>

        {error ? (
          <div
            role="alert"
            className="rounded-lg border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive"
          >
            {error}
          </div>
        ) : null}

        <Button
          type="submit"
          size="lg"
          disabled={submitting}
          className="mt-2 w-full"
        >
          {submitting ? (
            <>
              <LoaderCircle className="size-4 animate-spin" />
              {t("auth.creatingAccount")}
            </>
          ) : (
            t("auth.createOwnerAccount")
          )}
        </Button>
      </form>
    </div>
  )
}
