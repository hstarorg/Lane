import { useEffect, useState, type FormEvent } from "react"
import {
  Check,
  LoaderCircle,
  Lock,
  Package,
  Pencil,
  Plus,
  Trash2,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  createRegistry,
  deleteRegistry,
  listRegistries,
  updateRegistry,
  type RegistryItem,
} from "../api"

export function RegistriesSection() {
  const [items, setItems] = useState<RegistryItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const [formOpen, setFormOpen] = useState(false)
  const [editingId, setEditingId] = useState<number | null>(null)
  const [server, setServer] = useState("")
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [deletingId, setDeletingId] = useState<number | null>(null)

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
    setEditingId(null)
    setServer("")
    setUsername("")
    setPassword("")
    setFormError(null)
    setFormOpen(true)
  }

  function openEdit(item: RegistryItem) {
    setEditingId(item.id)
    setServer(item.server)
    setUsername(item.username)
    setPassword("")
    setFormError(null)
    setFormOpen(true)
  }

  function closeForm() {
    setFormOpen(false)
    setEditingId(null)
    setServer("")
    setUsername("")
    setPassword("")
    setFormError(null)
  }

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setFormError(null)
    setNotice(null)

    const cleanServer = server.trim()
    const cleanUser = username.trim()
    if (!cleanServer) {
      setFormError("Registry server is required (e.g. ghcr.io or scr.abcde.sh).")
      return
    }
    if (!cleanUser) {
      setFormError("Username is required.")
      return
    }
    if (editingId === null && !password) {
      setFormError("Password or access token is required.")
      return
    }

    setSaving(true)
    try {
      if (editingId === null) {
        const created = await createRegistry({
          server: cleanServer,
          username: cleanUser,
          password,
        })
        setItems((prev) =>
          [...prev, created].sort((a, b) => a.server.localeCompare(b.server)),
        )
        setNotice(`Saved credentials for ${created.server}.`)
      } else {
        const updated = await updateRegistry(editingId, {
          server: cleanServer,
          username: cleanUser,
          ...(password ? { password } : {}),
        })
        setItems((prev) =>
          prev
            .map((it) => (it.id === updated.id ? updated : it))
            .sort((a, b) => a.server.localeCompare(b.server)),
        )
        setNotice(`Updated credentials for ${updated.server}.`)
      }
      closeForm()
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

  async function handleDelete(item: RegistryItem) {
    setDeletingId(item.id)
    setError(null)
    setNotice(null)
    try {
      await deleteRegistry(item.id)
      setItems((prev) => prev.filter((it) => it.id !== item.id))
      if (editingId === item.id) {
        closeForm()
      }
      setNotice(`Removed credentials for ${item.server}.`)
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "Failed to delete registry credentials.",
      )
    } finally {
      setDeletingId(null)
    }
  }

  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">Container registries</h2>
          <p className="text-xs text-muted-foreground">
            Encrypted globally and injected on deploy for both local and remote
            agents. Compose merges with host{" "}
            <code className="font-mono">~/.docker/config.json</code> (Lane
            entries take priority); Kubernetes syncs Secret{" "}
            <code className="font-mono">lane-registry-auth</code>.
          </p>
        </div>
        {!formOpen ? (
          <Button type="button" variant="outline" size="sm" onClick={openCreate}>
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

      {formOpen ? (
        <form
          onSubmit={handleSubmit}
          className="space-y-4 rounded-xl border border-border bg-muted/20 p-4"
          noValidate
        >
          <div className="text-sm font-medium">
            {editingId === null
              ? "Add registry credentials"
              : "Update registry credentials"}
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            <div className="space-y-1.5">
              <Label htmlFor="registry-server">Server</Label>
              <Input
                id="registry-server"
                type="text"
                placeholder="ghcr.io or scr.abcde.sh"
                value={server}
                onChange={(e) => setServer(e.target.value)}
                disabled={saving}
                className="h-9 font-mono text-xs"
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="registry-username">Username</Label>
              <Input
                id="registry-username"
                type="text"
                autoComplete="off"
                placeholder="robot or github user"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                disabled={saving}
                className="h-9"
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="registry-password">Password / Token</Label>
              <Input
                id="registry-password"
                type="password"
                autoComplete="new-password"
                placeholder={
                  editingId === null
                    ? "PAT or password"
                    : "Leave blank to keep existing"
                }
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={saving}
                className="h-9"
              />
            </div>
          </div>

          {formError ? (
            <div
              role="alert"
              className="rounded-lg border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive"
            >
              {formError}
            </div>
          ) : null}

          <div className="flex items-center gap-2">
            <Button type="submit" size="sm" disabled={saving}>
              {saving
                ? "Saving..."
                : editingId === null
                  ? "Save registry"
                  : "Update registry"}
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={saving}
              onClick={closeForm}
            >
              Cancel
            </Button>
          </div>
        </form>
      ) : null}

      {loading ? (
        <div className="flex items-center gap-2 border-y border-border py-6 text-sm text-muted-foreground">
          <LoaderCircle className="size-4 animate-spin" />
          Loading registries...
        </div>
      ) : items.length === 0 ? (
        <p className="border-y border-border py-5 text-sm text-muted-foreground">
          No private registries configured. Public images and any mounted host
          Docker credentials still work automatically.
        </p>
      ) : (
        <ul className="divide-y divide-border border-y border-border">
          {items.map((item) => (
            <li
              key={item.id}
              className="flex flex-wrap items-center justify-between gap-3 py-3 text-sm"
            >
              <div className="min-w-0 space-y-0.5">
                <div className="flex flex-wrap items-center gap-2">
                  <Package className="size-4 shrink-0 text-muted-foreground" />
                  <span className="font-mono font-medium">{item.server}</span>
                  {item.has_password ? (
                    <span className="inline-flex items-center gap-1 rounded-full border border-border bg-muted/60 px-2 py-0.5 text-[11px] text-muted-foreground">
                      <Lock className="size-2.5" />
                      Encrypted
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
                  disabled={deletingId !== null}
                  onClick={() => openEdit(item)}
                >
                  <Pencil className="size-3.5" />
                  Edit
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={deletingId !== null}
                  onClick={() => void handleDelete(item)}
                  className="text-muted-foreground hover:text-destructive"
                >
                  <Trash2 className="size-3.5" />
                  {deletingId === item.id ? "Removing..." : "Remove"}
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
