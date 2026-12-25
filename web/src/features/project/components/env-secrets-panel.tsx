import { useState } from "react"
import { Plus, Trash2, X } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"

export interface EnvRow {
  id: string
  key: string
  value: string
}

interface EnvSecretsPanelProps {
  envRows: EnvRow[]
  onEnvRowsChange: (next: EnvRow[]) => void
  secretKeys: string[]
  onAddSecret: (key: string, value: string) => void
  onRemoveSecret: (key: string) => void
}

const ENV_KEY_RE = /^[A-Za-z_][A-Za-z0-9_]*$/

export function EnvSecretsPanel({
  envRows,
  onEnvRowsChange,
  secretKeys,
  onAddSecret,
  onRemoveSecret,
}: EnvSecretsPanelProps) {
  const [addingSecret, setAddingSecret] = useState(false)
  const [newSecretKey, setNewSecretKey] = useState("")
  const [newSecretVal, setNewSecretVal] = useState("")
  const [secretError, setSecretError] = useState<string | null>(null)

  function addEnvRow() {
    onEnvRowsChange([
      ...envRows,
      { id: `${Date.now()}-${Math.random()}`, key: "", value: "" },
    ])
  }

  function updateEnvRow(id: string, field: "key" | "value", val: string) {
    onEnvRowsChange(
      envRows.map((row) => (row.id === id ? { ...row, [field]: val } : row)),
    )
  }

  function removeEnvRow(id: string) {
    onEnvRowsChange(envRows.filter((row) => row.id !== id))
  }

  function handleSaveSecret() {
    setSecretError(null)
    const key = newSecretKey.trim()
    if (!key) {
      setSecretError("Enter a secret key name.")
      return
    }
    if (!ENV_KEY_RE.test(key)) {
      setSecretError("Use letters, numbers, and underscores only.")
      return
    }
    if (!newSecretVal) {
      setSecretError("Enter a secret value.")
      return
    }
    onAddSecret(key, newSecretVal)
    setNewSecretKey("")
    setNewSecretVal("")
    setAddingSecret(false)
  }

  return (
    <div className="space-y-6">
      <section className="space-y-3 border-t border-border pt-5">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-medium text-foreground">Environment</h2>
          <Button type="button" variant="ghost" size="sm" onClick={addEnvRow}>
            <Plus className="size-3.5" />
            Add
          </Button>
        </div>

        {envRows.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No environment variables.
          </p>
        ) : (
          <div className="space-y-2">
            {envRows.map((row) => (
              <div
                key={row.id}
                className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_auto] items-center gap-2"
              >
                <Input
                  aria-label="Variable name"
                  placeholder="KEY"
                  value={row.key}
                  onChange={(e) => updateEnvRow(row.id, "key", e.target.value)}
                  className="h-9 bg-background font-mono text-sm"
                />
                <Input
                  aria-label="Variable value"
                  placeholder="value"
                  value={row.value}
                  onChange={(e) =>
                    updateEnvRow(row.id, "value", e.target.value)
                  }
                  className="h-9 bg-background font-mono text-sm"
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`Remove ${row.key || "variable"}`}
                  onClick={() => removeEnvRow(row.id)}
                >
                  <Trash2 className="size-4 text-muted-foreground" />
                </Button>
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="space-y-3 border-t border-border pt-5">
        <div className="flex items-center justify-between">
          <div>
            <h2 className="text-sm font-medium text-foreground">Secrets</h2>
            <p className="text-xs text-muted-foreground">
              Write-only · masked in release logs
            </p>
          </div>
          {!addingSecret ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => setAddingSecret(true)}
            >
              <Plus className="size-3.5" />
              Add
            </Button>
          ) : null}
        </div>

        {secretKeys.length === 0 && !addingSecret ? (
          <p className="text-sm text-muted-foreground">No secrets stored.</p>
        ) : null}

        {secretKeys.length > 0 ? (
          <ul className="divide-y divide-border/70">
            {secretKeys.map((key) => (
              <li
                key={key}
                className="flex items-center justify-between gap-2 py-2 text-sm"
              >
                <span className="truncate font-mono text-foreground">
                  {key}
                </span>
                <div className="flex items-center gap-2">
                  <span className="font-mono text-xs text-muted-foreground">
                    ••••••••
                  </span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`Remove secret ${key}`}
                    onClick={() => onRemoveSecret(key)}
                  >
                    <Trash2 className="size-3.5 text-muted-foreground" />
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        ) : null}

        {addingSecret ? (
          <div className="space-y-2 rounded-lg border border-border bg-background p-3">
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <Input
                aria-label="New secret key"
                placeholder="SECRET_KEY"
                value={newSecretKey}
                onChange={(e) => setNewSecretKey(e.target.value)}
                autoFocus
                className="h-9 font-mono text-sm"
              />
              <Input
                aria-label="New secret value"
                type="password"
                placeholder="Value"
                value={newSecretVal}
                onChange={(e) => setNewSecretVal(e.target.value)}
                className="h-9 font-mono text-sm"
              />
            </div>

            {secretError ? (
              <p className="text-xs text-destructive">{secretError}</p>
            ) : null}

            <div className="flex items-center justify-end gap-2">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => {
                  setAddingSecret(false)
                  setNewSecretKey("")
                  setNewSecretVal("")
                  setSecretError(null)
                }}
              >
                <X className="size-3.5" />
                Cancel
              </Button>
              <Button type="button" size="sm" onClick={handleSaveSecret}>
                Set secret
              </Button>
            </div>
          </div>
        ) : null}
      </section>
    </div>
  )
}
