import { useState } from "react"
import { KeyRound, Lock, Plus, Trash2 } from "lucide-react"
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
  }

  return (
    <div className="space-y-4">
      <section className="overflow-hidden rounded-xl border border-border bg-card">
        <div className="flex items-center justify-between border-b border-border bg-muted/35 px-3.5 py-2">
          <div className="flex items-center gap-2">
            <KeyRound className="size-4 text-muted-foreground" />
            <h2 className="text-xs font-medium text-foreground">
              Environment variables
            </h2>
            <span className="font-mono text-xs text-muted-foreground">
              .env
            </span>
          </div>
          <Button type="button" variant="ghost" size="xs" onClick={addEnvRow}>
            <Plus className="size-3" />
            Add variable
          </Button>
        </div>

        <div className="space-y-2 p-3">
          {envRows.length === 0 ? (
            <p className="py-3 text-center text-xs text-muted-foreground">
              No plaintext variables configured.
            </p>
          ) : (
            envRows.map((row) => (
              <div
                key={row.id}
                className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_auto] items-center gap-1.5"
              >
                <Input
                  aria-label="Variable name"
                  placeholder="KEY"
                  value={row.key}
                  onChange={(e) => updateEnvRow(row.id, "key", e.target.value)}
                  className="h-8 font-mono text-xs"
                />
                <Input
                  aria-label="Variable value"
                  placeholder="value"
                  value={row.value}
                  onChange={(e) =>
                    updateEnvRow(row.id, "value", e.target.value)
                  }
                  className="h-8 font-mono text-xs"
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`Remove ${row.key || "variable"}`}
                  onClick={() => removeEnvRow(row.id)}
                >
                  <Trash2 className="size-3.5 text-muted-foreground" />
                </Button>
              </div>
            ))
          )}
        </div>
      </section>

      <section className="overflow-hidden rounded-xl border border-border bg-card">
        <div className="flex items-center justify-between border-b border-border bg-muted/35 px-3.5 py-2">
          <div className="flex items-center gap-2">
            <Lock className="size-4 text-muted-foreground" />
            <h2 className="text-xs font-medium text-foreground">
              Encrypted secrets
            </h2>
          </div>
          <span className="text-[11px] text-muted-foreground">
            Write-only · masked in logs
          </span>
        </div>

        <div className="space-y-3 p-3">
          {secretKeys.length === 0 ? (
            <p className="py-1 text-xs text-muted-foreground">
              No secrets stored yet. Values are encrypted at rest and never
              returned to the browser.
            </p>
          ) : (
            <ul className="divide-y divide-border rounded-lg border border-border">
              {secretKeys.map((key) => (
                <li
                  key={key}
                  className="flex items-center justify-between gap-2 px-2.5 py-1.5 text-xs"
                >
                  <span className="truncate font-mono font-medium text-foreground">
                    {key}
                  </span>
                  <div className="flex items-center gap-2">
                    <span className="font-mono text-[11px] text-muted-foreground">
                      ••••••••
                    </span>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-xs"
                      aria-label={`Remove secret ${key}`}
                      onClick={() => onRemoveSecret(key)}
                    >
                      <Trash2 className="size-3 text-muted-foreground" />
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}

          <div className="space-y-2 border-t border-border pt-2.5">
            <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
              <Input
                aria-label="New secret key"
                placeholder="SECRET_KEY"
                value={newSecretKey}
                onChange={(e) => setNewSecretKey(e.target.value)}
                className="h-8 font-mono text-xs"
              />
              <Input
                aria-label="New secret value"
                type="password"
                placeholder="Secret value"
                value={newSecretVal}
                onChange={(e) => setNewSecretVal(e.target.value)}
                className="h-8 font-mono text-xs"
              />
            </div>

            {secretError ? (
              <p className="text-xs text-destructive">{secretError}</p>
            ) : null}

            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={handleSaveSecret}
              className="w-full"
            >
              <Plus className="size-3.5" />
              Set secret
            </Button>
          </div>
        </div>
      </section>
    </div>
  )
}
