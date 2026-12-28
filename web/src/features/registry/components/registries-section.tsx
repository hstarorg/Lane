import { useEffect, useState, type FormEvent } from "react"
import {
  Check,
  Eye,
  EyeOff,
  LoaderCircle,
  Lock,
  Package,
  Pencil,
  PlugZap,
  Plus,
  Trash2,
} from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  createRegistry,
  deleteRegistry,
  listRegistries,
  testRegistry,
  updateRegistry,
  type RegistryItem,
} from "../api"

const DOCKER_HUB_SERVER = "https://index.docker.io/v1/"

const REGISTRY_PRESETS = [
  { label: "Docker Hub", value: "docker.io", canonical: DOCKER_HUB_SERVER },
  { label: "GHCR", value: "ghcr.io", canonical: "ghcr.io" },
  { label: "Quay", value: "quay.io", canonical: "quay.io" },
  {
    label: "GitLab",
    value: "registry.gitlab.com",
    canonical: "registry.gitlab.com",
  },
] as const

function displayServerName(server: string): { title: string; raw?: string } {
  if (server === DOCKER_HUB_SERVER) {
    return { title: "Docker Hub", raw: "docker.io" }
  }
  return { title: server }
}

export function RegistriesSection() {
  const { t } = useTranslation()
  const [items, setItems] = useState<RegistryItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const [dialogOpen, setDialogOpen] = useState(false)
  const [editingItem, setEditingItem] = useState<RegistryItem | null>(null)
  const [server, setServer] = useState("")
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [isInsecure, setIsInsecure] = useState(false)
  const [showPassword, setShowPassword] = useState(false)
  const [saving, setSaving] = useState(false)
  const [testingForm, setTestingForm] = useState(false)
  const [testSuccess, setTestSuccess] = useState<string | null>(null)
  const [formError, setFormError] = useState<string | null>(null)

  const [testingRowId, setTestingRowId] = useState<number | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<RegistryItem | null>(null)
  const [deleting, setDeleting] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    listRegistries(controller.signal)
      .then((list) => {
        setItems(list)
        setError(null)
      })
      .catch((err: unknown) => {
        if (err instanceof DOMException && err.name === "AbortError") return
        setError(err instanceof Error ? err.message : t("registries.errLoad"))
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false)
        }
      })
    return () => controller.abort()
  }, [t])

  function openCreate() {
    setEditingItem(null)
    setServer("")
    setUsername("")
    setPassword("")
    setIsInsecure(false)
    setShowPassword(false)
    setFormError(null)
    setTestSuccess(null)
    setDialogOpen(true)
  }

  function openEdit(item: RegistryItem) {
    setEditingItem(item)
    setServer(item.server === DOCKER_HUB_SERVER ? "docker.io" : item.server)
    setUsername(item.username)
    setPassword("")
    setIsInsecure(item.is_insecure)
    setShowPassword(false)
    setFormError(null)
    setTestSuccess(null)
    setDialogOpen(true)
  }

  function handleDialogOpenChange(next: boolean) {
    if (!next && (saving || testingForm)) return
    setDialogOpen(next)
    if (!next) {
      setFormError(null)
      setTestSuccess(null)
      setShowPassword(false)
    }
  }

  async function handleTestForm() {
    setFormError(null)
    setTestSuccess(null)

    const cleanServer = server.trim()
    const cleanUser = username.trim()
    if (!cleanServer) {
      setFormError(t("registries.errServerRequired"))
      return
    }
    if (!cleanUser) {
      setFormError(t("registries.errUsernameRequired"))
      return
    }
    if (editingItem === null && !password) {
      setFormError(t("registries.errPasswordRequired"))
      return
    }

    setTestingForm(true)
    try {
      const res = await testRegistry({
        ...(editingItem ? { id: editingItem.id } : {}),
        server: cleanServer,
        username: cleanUser,
        ...(password ? { password } : {}),
        is_insecure: isInsecure,
      })
      if (res.ok) {
        setTestSuccess(
          t("registries.connectedSuccess", {
            name: displayServerName(res.server).title,
          }),
        )
      } else {
        setFormError(res.error || t("registries.errAuthFailed"))
      }
    } catch (err) {
      setFormError(
        err instanceof Error ? err.message : t("registries.errTestFailed"),
      )
    } finally {
      setTestingForm(false)
    }
  }

  async function handleTestRow(item: RegistryItem) {
    setTestingRowId(item.id)
    setError(null)
    setNotice(null)
    try {
      const res = await testRegistry({ id: item.id })
      const name = displayServerName(res.server || item.server).title
      if (res.ok) {
        setNotice(t("registries.connectedSuccess", { name }))
      } else {
        setError(`${name}: ${res.error || t("registries.errAuthFailed")}`)
      }
    } catch (err) {
      setError(
        err instanceof Error ? err.message : t("registries.errTestFailed"),
      )
    } finally {
      setTestingRowId(null)
    }
  }

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setFormError(null)
    setNotice(null)

    const cleanServer = server.trim()
    const cleanUser = username.trim()
    if (!cleanServer) {
      setFormError(t("registries.errServerRequired"))
      return
    }
    if (!cleanUser) {
      setFormError(t("registries.errUsernameRequired"))
      return
    }
    if (editingItem === null && !password) {
      setFormError(t("registries.errPasswordRequired"))
      return
    }

    setSaving(true)
    try {
      if (editingItem === null) {
        const created = await createRegistry({
          server: cleanServer,
          username: cleanUser,
          password,
          is_insecure: isInsecure,
        })
        setItems((prev) =>
          [...prev, created].sort((a, b) => a.server.localeCompare(b.server)),
        )
        setNotice(
          t("registries.savedSuccess", {
            name: displayServerName(created.server).title,
          }),
        )
      } else {
        const updated = await updateRegistry(editingItem.id, {
          server: cleanServer,
          username: cleanUser,
          ...(password ? { password } : {}),
          is_insecure: isInsecure,
        })
        setItems((prev) =>
          prev
            .map((it) => (it.id === updated.id ? updated : it))
            .sort((a, b) => a.server.localeCompare(b.server)),
        )
        setNotice(
          t("registries.updatedSuccess", {
            name: displayServerName(updated.server).title,
          }),
        )
      }
      setDialogOpen(false)
    } catch (err) {
      setFormError(
        err instanceof Error ? err.message : t("registries.errSaveFailed"),
      )
    } finally {
      setSaving(false)
    }
  }

  async function handleConfirmDelete() {
    if (!deleteTarget) return
    setDeleting(true)
    setError(null)
    setNotice(null)
    try {
      await deleteRegistry(deleteTarget.id)
      setItems((prev) => prev.filter((it) => it.id !== deleteTarget.id))
      setNotice(
        t("registries.removedSuccess", {
          name: displayServerName(deleteTarget.server).title,
        }),
      )
      setDeleteTarget(null)
    } catch (err) {
      setError(
        err instanceof Error ? err.message : t("registries.errDeleteFailed"),
      )
      setDeleteTarget(null)
    } finally {
      setDeleting(false)
    }
  }

  const normalizedInput = server.trim().toLowerCase()

  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-base font-semibold">{t("registries.title")}</h2>
          <p className="text-xs text-muted-foreground">
            {t("registries.descBefore")}{" "}
            <code className="font-mono">~/.docker/config.json</code>{" "}
            {t("registries.descMiddle")}{" "}
            <code className="font-mono">lane-registry-auth</code>.
          </p>
        </div>
        {loading || items.length > 0 ? (
          <Button type="button" size="sm" onClick={openCreate}>
            <Plus className="size-3.5" />
            {t("registries.addRegistry")}
          </Button>
        ) : null}
      </div>
      {notice ? (
        <div
          role="status"
          className="flex items-center justify-between gap-3 rounded-lg border border-teal-600/20 bg-teal-600/10 px-4 py-2 text-sm text-teal-800 dark:text-teal-200"
        >
          <div className="flex items-center gap-2">
            <Check className="size-4 shrink-0" />
            <span>{notice}</span>
          </div>
          <button
            type="button"
            onClick={() => setNotice(null)}
            className="text-xs underline underline-offset-2 opacity-80 hover:opacity-100"
          >
            {t("common.dismiss")}
          </button>
        </div>
      ) : null}

      {error ? (
        <div
          role="alert"
          className="rounded-lg border border-destructive/30 bg-destructive/5 px-3.5 py-2.5 text-sm text-destructive"
        >
          {error}
        </div>
      ) : null}

      {loading ? (
        <div className="flex items-center gap-2 border-y border-border py-6 text-sm text-muted-foreground">
          <LoaderCircle className="size-4 animate-spin" />
          {t("registries.loading")}
        </div>
      ) : items.length === 0 ? (
        <div className="flex flex-col items-start gap-3 rounded-xl border border-dashed border-border bg-muted/15 px-5 py-6">
          <div className="space-y-1">
            <p className="text-sm font-medium text-foreground">
              {t("registries.emptyTitle")}
            </p>
            <p className="text-sm text-muted-foreground">
              {t("registries.emptyDesc")}
            </p>
          </div>
          <Button type="button" size="sm" onClick={openCreate}>
            <Plus className="size-3.5" />
            {t("registries.addRegistry")}
          </Button>
        </div>
      ) : (
        <ul className="divide-y divide-border rounded-xl border border-border bg-background">
          {items.map((item) => {
            const display = displayServerName(item.server)
            return (
              <li
                key={item.id}
                className="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5 text-sm"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <Package className="size-4 shrink-0 text-muted-foreground" />
                    <span className="font-mono font-medium text-foreground">
                      {display.title}
                    </span>
                    {display.raw ? (
                      <span className="font-mono text-xs text-muted-foreground">
                        {display.raw}
                      </span>
                    ) : null}
                    {item.has_password ? (
                      <span className="inline-flex items-center gap-1 rounded-full border border-border bg-muted/60 px-2 py-0.5 text-[11px] text-muted-foreground">
                        <Lock className="size-2.5" />
                        {t("registries.encrypted")}
                      </span>
                    ) : null}
                    {item.is_insecure ? (
                      <span className="inline-flex items-center rounded-full border border-amber-500/25 bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:border-amber-400/25 dark:bg-amber-400/10 dark:text-amber-300">
                        {t("registries.insecureBadge")}
                      </span>
                    ) : null}
                  </div>
                  <div className="pl-6 text-xs text-muted-foreground">
                    {t("registries.usernamePrefix")}{" "}
                    <span className="font-mono text-foreground/80">
                      {item.username}
                    </span>
                  </div>
                </div>

                <div className="flex items-center gap-1.5">
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={testingRowId !== null}
                    onClick={() => void handleTestRow(item)}
                  >
                    {testingRowId === item.id ? (
                      <LoaderCircle className="size-3.5 animate-spin" />
                    ) : (
                      <PlugZap className="size-3.5" />
                    )}
                    {testingRowId === item.id
                      ? t("registries.testing")
                      : t("registries.test")}
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={testingRowId === item.id}
                    onClick={() => openEdit(item)}
                  >
                    <Pencil className="size-3.5" />
                    {t("common.edit")}
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={testingRowId === item.id}
                    onClick={() => setDeleteTarget(item)}
                    className="text-muted-foreground hover:text-destructive"
                  >
                    <Trash2 className="size-3.5" />
                    {t("common.remove")}
                  </Button>
                </div>
              </li>
            )
          })}
        </ul>
      )}

      <Dialog open={dialogOpen} onOpenChange={handleDialogOpenChange}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {editingItem === null
                ? t("registries.dialogAddTitle")
                : t("registries.dialogEditTitle")}
            </DialogTitle>
            <DialogDescription>{t("registries.dialogDesc")}</DialogDescription>
          </DialogHeader>

          <form onSubmit={handleSubmit} className="space-y-4" noValidate>
            <div className="space-y-2">
              <Label htmlFor="registry-server">
                {t("registries.serverLabel")}
              </Label>
              <div className="flex flex-wrap gap-1.5">
                {REGISTRY_PRESETS.map((preset) => {
                  const active =
                    normalizedInput === preset.value ||
                    normalizedInput === preset.canonical
                  return (
                    <button
                      key={preset.value}
                      type="button"
                      disabled={saving || testingForm}
                      onClick={() => {
                        setServer(preset.value)
                        setTestSuccess(null)
                        setFormError(null)
                      }}
                      className={cn(
                        "rounded-md border px-2.5 py-1 text-xs font-medium transition-colors",
                        active
                          ? "border-foreground bg-foreground text-background"
                          : "border-border bg-muted/35 text-muted-foreground hover:bg-muted hover:text-foreground",
                      )}
                    >
                      {preset.label}
                    </button>
                  )
                })}
              </div>
              <Input
                id="registry-server"
                type="text"
                placeholder={t("registries.serverPlaceholder")}
                value={server}
                onChange={(e) => {
                  setServer(e.target.value)
                  setTestSuccess(null)
                }}
                disabled={saving || testingForm}
                autoFocus
                className="h-9 font-mono text-sm"
              />
              <p className="text-xs text-muted-foreground">
                {t("registries.serverHintBefore")}{" "}
                <span className="font-mono text-foreground">docker.io</span>{" "}
                {t("registries.serverHintAfter")}
              </p>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="registry-username">
                {t("registries.usernameLabel")}
              </Label>
              <Input
                id="registry-username"
                type="text"
                autoComplete="off"
                placeholder={t("registries.usernamePlaceholder")}
                value={username}
                onChange={(e) => {
                  setUsername(e.target.value)
                  setTestSuccess(null)
                }}
                disabled={saving || testingForm}
                className="h-9"
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="registry-password">
                {t("registries.passwordLabel")}
                {editingItem !== null ? (
                  <span className="font-normal text-muted-foreground">
                    {" "}
                    ({t("common.optional")})
                  </span>
                ) : null}
              </Label>
              <div className="relative">
                <Input
                  id="registry-password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="new-password"
                  placeholder={
                    editingItem === null
                      ? t("registries.passwordPlaceholderNew")
                      : t("registries.passwordPlaceholderEdit")
                  }
                  value={password}
                  onChange={(e) => {
                    setPassword(e.target.value)
                    setTestSuccess(null)
                  }}
                  disabled={saving || testingForm}
                  className="h-9 pr-9 font-mono text-sm"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((v) => !v)}
                  aria-label={
                    showPassword
                      ? t("auth.hidePassword")
                      : t("auth.showPassword")
                  }
                  className="absolute inset-y-0 right-0 flex items-center px-2.5 text-muted-foreground hover:text-foreground"
                >
                  {showPassword ? (
                    <EyeOff className="size-4" />
                  ) : (
                    <Eye className="size-4" />
                  )}
                </button>
              </div>
            </div>

            <div className="flex items-start gap-2.5 pt-0.5">
              <Checkbox
                id="registry-insecure"
                checked={isInsecure}
                disabled={saving || testingForm}
                onCheckedChange={(checked) => {
                  setIsInsecure(Boolean(checked))
                  setTestSuccess(null)
                }}
                className="mt-0.5"
              />
              <div className="space-y-0.5">
                <Label
                  htmlFor="registry-insecure"
                  className="cursor-pointer font-normal"
                >
                  {t("registries.insecureLabel")}
                </Label>
                <p className="text-xs text-muted-foreground">
                  {t("registries.insecureHint")}
                </p>
              </div>
            </div>

            {testSuccess ? (
              <div
                role="status"
                className="flex items-center gap-2 rounded-lg border border-teal-600/20 bg-teal-600/10 px-3 py-2 text-sm text-teal-800 dark:text-teal-200"
              >
                <Check className="size-4 shrink-0" />
                <span>{testSuccess}</span>
              </div>
            ) : null}

            {formError ? (
              <div
                role="alert"
                className="rounded-lg border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive"
              >
                {formError}
              </div>
            ) : null}

            <DialogFooter className="sm:justify-between">
              <Button
                type="button"
                variant="outline"
                disabled={saving || testingForm}
                onClick={() => void handleTestForm()}
              >
                {testingForm ? (
                  <LoaderCircle className="size-3.5 animate-spin" />
                ) : (
                  <PlugZap className="size-3.5" />
                )}
                {testingForm ? t("registries.testing") : t("registries.test")}
              </Button>
              <div className="flex items-center gap-2">
                <Button
                  type="button"
                  variant="outline"
                  disabled={saving || testingForm}
                  onClick={() => handleDialogOpenChange(false)}
                >
                  {t("common.cancel")}
                </Button>
                <Button type="submit" disabled={saving || testingForm}>
                  {saving
                    ? t("common.saving")
                    : editingItem === null
                      ? t("registries.addRegistry")
                      : t("registries.saveChanges")}
                </Button>
              </div>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog
        open={deleteTarget !== null}
        onOpenChange={(next) => {
          if (!next && !deleting) setDeleteTarget(null)
        }}
      >
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {t("registries.deleteTitle", {
                name: deleteTarget
                  ? displayServerName(deleteTarget.server).title
                  : "registry",
              })}
            </DialogTitle>
            <DialogDescription>
              {t("registries.deleteDescBefore")}{" "}
              <span className="font-mono text-foreground">
                {deleteTarget?.server}
              </span>
              . {t("registries.deleteDescAfter")}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={deleting}
              onClick={() => setDeleteTarget(null)}
            >
              {t("common.cancel")}
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={deleting}
              onClick={() => void handleConfirmDelete()}
            >
              {deleting ? t("common.removing") : t("common.remove")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  )
}
