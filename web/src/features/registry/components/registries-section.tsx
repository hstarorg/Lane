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
        setError(
          err instanceof Error
            ? err.message
            : "Failed to load container registries.",
        )
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false)
        }
      })
    return () => controller.abort()
  }, [])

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
      setFormError(
        "Registry server is required (e.g. docker.io, ghcr.io, or your private host).",
      )
      return
    }
    if (!cleanUser) {
      setFormError("Username is required.")
      return
    }
    if (editingItem === null && !password) {
      setFormError("Password or access token is required.")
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
          `Connected to ${displayServerName(res.server).title} successfully.`,
        )
      } else {
        setFormError(res.error || "Registry authentication failed.")
      }
    } catch (err) {
      setFormError(
        err instanceof Error
          ? err.message
          : "Failed to test registry credentials.",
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
        setNotice(`Connected to ${name} successfully.`)
      } else {
        setError(`${name}: ${res.error || "Authentication failed."}`)
      }
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "Failed to test registry credentials.",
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
      setFormError(
        "Registry server is required (e.g. docker.io, ghcr.io, or your private host).",
      )
      return
    }
    if (!cleanUser) {
      setFormError("Username is required.")
      return
    }
    if (editingItem === null && !password) {
      setFormError("Password or access token is required.")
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
          `Saved credentials for ${displayServerName(created.server).title}.`,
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
          `Updated credentials for ${displayServerName(updated.server).title}.`,
        )
      }
      setDialogOpen(false)
    } catch (err) {
      setFormError(
        err instanceof Error
          ? err.message
          : "Failed to save registry credentials.",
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
        `Removed credentials for ${displayServerName(deleteTarget.server).title}.`,
      )
      setDeleteTarget(null)
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "Failed to delete registry credentials.",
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
          <h2 className="text-base font-semibold">Container registries</h2>
          <p className="text-xs text-muted-foreground">
            Encrypted globally and injected on deploy for both local and remote
            agents. Compose merges with host{" "}
            <code className="font-mono">~/.docker/config.json</code> (Lane
            entries take priority); Kubernetes syncs Secret{" "}
            <code className="font-mono">lane-registry-auth</code>.
          </p>
        </div>
        {loading || items.length > 0 ? (
          <Button type="button" size="sm" onClick={openCreate}>
            <Plus className="size-3.5" />
            Add registry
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
                Dismiss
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
              Loading registries...
            </div>
          ) : items.length === 0 ? (
            <div className="flex flex-col items-start gap-3 rounded-xl border border-dashed border-border bg-muted/15 px-5 py-6">
              <div className="space-y-1">
                <p className="text-sm font-medium text-foreground">
                  No private registries configured
                </p>
                <p className="text-sm text-muted-foreground">
                  Public images and any mounted host Docker credentials work
                  automatically. Add credentials here to pull private images
                  across local and remote agents.
                </p>
              </div>
              <Button
                type="button"
                size="sm"
                onClick={openCreate}
              >
                <Plus className="size-3.5" />
                Add registry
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
                            Encrypted
                          </span>
                        ) : null}
                        {item.is_insecure ? (
                          <span className="inline-flex items-center rounded-full border border-amber-500/25 bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:border-amber-400/25 dark:bg-amber-400/10 dark:text-amber-300">
                            HTTP / Insecure TLS
                          </span>
                        ) : null}
                      </div>
                      <div className="pl-6 text-xs text-muted-foreground">
                        Username:{" "}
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
                        {testingRowId === item.id ? "Testing..." : "Test"}
                      </Button>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={testingRowId === item.id}
                        onClick={() => openEdit(item)}
                      >
                        <Pencil className="size-3.5" />
                        Edit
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
                        Remove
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
                ? "Add container registry"
                : "Edit container registry"}
            </DialogTitle>
            <DialogDescription>
              Credentials are encrypted at rest and injected automatically
              during image pulls on local and remote targets.
            </DialogDescription>
          </DialogHeader>

          <form onSubmit={handleSubmit} className="space-y-4" noValidate>
            <div className="space-y-2">
              <Label htmlFor="registry-server">Registry server</Label>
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
                placeholder="ghcr.io or registry.example.com"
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
                Enter the registry hostname (use{" "}
                <span className="font-mono text-foreground">docker.io</span> for
                Docker Hub).
              </p>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="registry-username">Username</Label>
              <Input
                id="registry-username"
                type="text"
                autoComplete="off"
                placeholder="robot-user or account name"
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
                Password / Access token
                {editingItem !== null ? (
                  <span className="font-normal text-muted-foreground">
                    {" "}
                    (optional)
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
                      ? "Personal access token or password"
                      : "Leave blank to keep existing password"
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
                  aria-label={showPassword ? "Hide password" : "Show password"}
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
                  Allow insecure HTTP / self-signed TLS
                </Label>
                <p className="text-xs text-muted-foreground">
                  Allows plain HTTP and self-signed certificates when testing
                  this registry.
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
                {testingForm ? "Testing..." : "Test"}
              </Button>
              <div className="flex items-center gap-2">
                <Button
                  type="button"
                  variant="outline"
                  disabled={saving || testingForm}
                  onClick={() => handleDialogOpenChange(false)}
                >
                  Cancel
                </Button>
                <Button type="submit" disabled={saving || testingForm}>
                  {saving
                    ? "Saving..."
                    : editingItem === null
                      ? "Add registry"
                      : "Save changes"}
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
              Remove{" "}
              {deleteTarget
                ? displayServerName(deleteTarget.server).title
                : "registry"}
              ?
            </DialogTitle>
            <DialogDescription>
              Deletes stored credentials for{" "}
              <span className="font-mono text-foreground">
                {deleteTarget?.server}
              </span>
              . Future deployments pulling private images from this registry
              will fail unless host credentials are mounted.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={deleting}
              onClick={() => setDeleteTarget(null)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={deleting}
              onClick={() => void handleConfirmDelete()}
            >
              {deleting ? "Removing..." : "Remove"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  )
}
