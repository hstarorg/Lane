import { useState } from "react"
import { Eye, EyeOff, Plus, Trash2 } from "lucide-react"
import { cn } from "cn"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { formatDotEnv, parseDotEnv } from "../dotenv"
import type { TargetType } from "../types"

export interface EnvRow {
  id: string
  key: string
  value: string
}

export interface SecretRow {
  id: string
  key: string
  /** null means an existing server secret whose plaintext has not been modified locally. */
  value: string | null
  isNew?: boolean
}

type EditorMode = "form" | "text"

interface EnvSecretsPanelProps {
  targetType: TargetType
  envRows: EnvRow[]
  onEnvRowsChange: (next: EnvRow[]) => void
  secretRows: SecretRow[]
  serverSecrets: Record<string, string> | null
  onSecretRowsChange: (next: SecretRow[]) => void
  onRevealSecrets: () => Promise<Record<string, string>>
  resetVersion: number
}

function ModeToggle({
  mode,
  onChange,
  label,
}: {
  mode: EditorMode
  onChange: (next: EditorMode) => void
  label: string
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className="inline-flex items-center rounded-md border border-border bg-muted/40 p-0.5 text-xs"
    >
      {(
        [
          { id: "form", text: "Form" },
          { id: "text", text: ".env" },
        ] as const
      ).map((opt) => {
        const active = mode === opt.id
        return (
          <button
            key={opt.id}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(opt.id)}
            className={cn(
              "rounded px-2 py-0.5 font-medium transition-colors",
              active
                ? "bg-background text-foreground shadow-2xs"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            {opt.text}
          </button>
        )
      })}
    </div>
  )
}

export function EnvSecretsPanel({
  targetType,
  envRows,
  onEnvRowsChange,
  secretRows,
  serverSecrets,
  onSecretRowsChange,
  onRevealSecrets,
  resetVersion,
}: EnvSecretsPanelProps) {
  const [envMode, setEnvMode] = useState<EditorMode>("text")
  const [envText, setEnvText] = useState(() => formatDotEnv(envRows))

  const [secretMode, setSecretMode] = useState<EditorMode>("form")
  const [secretText, setSecretText] = useState("")
  const [secretTextUnlocked, setSecretTextUnlocked] = useState(false)
  const [revealedIds, setRevealedIds] = useState<Set<string>>(() => new Set())
  const [loadingSecrets, setLoadingSecrets] = useState(false)
  const [secretError, setSecretError] = useState<string | null>(null)

  const [prevResetVersion, setPrevResetVersion] = useState(resetVersion)
  if (prevResetVersion !== resetVersion) {
    setPrevResetVersion(resetVersion)
    setEnvText(formatDotEnv(envRows))
    setRevealedIds(new Set())
    setSecretTextUnlocked(false)
    setSecretText("")
    setSecretError(null)
  }

  function handleEnvModeChange(next: EditorMode) {
    if (next === envMode) return
    if (next === "text") {
      setEnvText(formatDotEnv(envRows))
    }
    setEnvMode(next)
  }

  function handleEnvTextChange(nextText: string) {
    setEnvText(nextText)
    const parsed = parseDotEnv(nextText)
    onEnvRowsChange(
      parsed.map((entry, idx) => ({
        id: `env-text-${entry.key}-${idx}`,
        key: entry.key,
        value: entry.value,
      })),
    )
  }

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

  function resolveSecretValue(
    row: SecretRow,
    loaded: Record<string, string> | null,
  ): string {
    if (row.value !== null) return row.value
    return loaded?.[row.key] ?? ""
  }

  async function ensureServerSecrets(): Promise<Record<string, string> | null> {
    const needsFetch =
      serverSecrets === null && secretRows.some((r) => r.value === null)
    if (!needsFetch) return serverSecrets
    setLoadingSecrets(true)
    setSecretError(null)
    try {
      return await onRevealSecrets()
    } catch (err) {
      setSecretError(
        err instanceof Error ? err.message : "Failed to reveal secrets.",
      )
      return null
    } finally {
      setLoadingSecrets(false)
    }
  }

  async function toggleRevealSecret(row: SecretRow) {
    if (revealedIds.has(row.id)) {
      setRevealedIds((prev) => {
        const next = new Set(prev)
        next.delete(row.id)
        return next
      })
      return
    }
    if (row.value === null && serverSecrets === null) {
      const loaded = await ensureServerSecrets()
      if (loaded === null) return
    }
    setRevealedIds((prev) => {
      const next = new Set(prev)
      next.add(row.id)
      return next
    })
  }

  function addSecretRow() {
    const id = `sec-new-${Date.now()}-${Math.random()}`
    onSecretRowsChange([
      ...secretRows,
      { id, key: "", value: "", isNew: true },
    ])
  }

  function updateSecretRow(id: string, field: "key" | "value", val: string) {
    onSecretRowsChange(
      secretRows.map((row) => {
        if (row.id !== id) return row
        if (field === "value") return { ...row, value: val }
        return { ...row, key: val }
      }),
    )
  }

  function removeSecretRow(id: string) {
    onSecretRowsChange(secretRows.filter((row) => row.id !== id))
    setRevealedIds((prev) => {
      if (!prev.has(id)) return prev
      const next = new Set(prev)
      next.delete(id)
      return next
    })
  }

  function handleSecretModeChange(next: EditorMode) {
    if (next === secretMode) return
    setSecretError(null)
    if (next === "text") {
      const hasStoredMasked = secretRows.some(
        (r) => !r.isNew && !revealedIds.has(r.id),
      )
      if (!hasStoredMasked) {
        setSecretText(
          formatDotEnv(
            secretRows.map((r) => ({
              key: r.key,
              value: resolveSecretValue(r, serverSecrets),
            })),
          ),
        )
        setSecretTextUnlocked(true)
      } else {
        setSecretTextUnlocked(false)
      }
    }
    setSecretMode(next)
  }

  async function handleUnlockSecretText() {
    const loaded = await ensureServerSecrets()
    if (loaded === null && secretRows.some((r) => r.value === null)) return
    setSecretText(
      formatDotEnv(
        secretRows.map((r) => ({
          key: r.key,
          value: resolveSecretValue(r, loaded),
        })),
      ),
    )
    setSecretTextUnlocked(true)
  }

  function handleSecretTextChange(nextText: string) {
    setSecretText(nextText)
    const parsed = parseDotEnv(nextText)
    onSecretRowsChange(
      parsed.map((entry, idx) => ({
        id: `sec-text-${entry.key}-${idx}`,
        key: entry.key,
        value: entry.value,
      })),
    )
  }

  return (
    <div className="space-y-4">
      <section className="space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-xs font-medium text-muted-foreground">
            Environment variables
          </h2>
          <div className="flex items-center gap-1.5">
            <ModeToggle
              mode={envMode}
              onChange={handleEnvModeChange}
              label="Environment editor mode"
            />
            {envMode === "form" ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={addEnvRow}
              >
                <Plus className="size-3.5" />
                Add
              </Button>
            ) : null}
          </div>
        </div>

        {envMode === "text" ? (
          <div className="space-y-1.5">
            <Textarea
              aria-label="Environment variables (.env)"
              placeholder={"LOG_LEVEL=info\nPORT=8080"}
              value={envText}
              onChange={(e) => handleEnvTextChange(e.target.value)}
              spellCheck={false}
              className="min-h-44 bg-background font-mono text-xs leading-relaxed shadow-2xs"
            />
            <p className="text-xs text-muted-foreground">
              One <span className="font-mono">KEY=value</span> per line. Blank
              lines and <span className="font-mono">#</span> comments are
              ignored.
            </p>
          </div>
        ) : envRows.length === 0 ? (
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

      {targetType === "kubernetes" ? (
        <section className="space-y-2.5 border-t border-border pt-4">
          <div className="flex items-center justify-between gap-2">
            <div>
              <h2 className="text-xs font-medium text-muted-foreground">
                Secrets
              </h2>
              <p className="text-xs text-muted-foreground/80">
                Encrypted at rest · masked in logs
              </p>
            </div>
            <div className="flex items-center gap-1.5">
              <ModeToggle
                mode={secretMode}
                onChange={handleSecretModeChange}
                label="Secrets editor mode"
              />
              {secretMode === "form" ? (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={addSecretRow}
                >
                  <Plus className="size-3.5" />
                  Add
                </Button>
              ) : null}
            </div>
          </div>

          {secretError ? (
            <p role="alert" className="text-xs text-destructive">
              {secretError}
            </p>
          ) : null}

          {secretMode === "text" ? (
            !secretTextUnlocked ? (
              <div className="flex items-center justify-between gap-3 rounded-lg border border-dashed border-border px-3 py-3">
                <div className="space-y-0.5">
                  <p className="font-mono text-xs text-muted-foreground">
                    ••••••••
                  </p>
                  <p className="text-xs text-muted-foreground">
                    Secrets are masked by default.
                  </p>
                </div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={loadingSecrets}
                  onClick={() => void handleUnlockSecretText()}
                >
                  <Eye className="size-3.5" />
                  {loadingSecrets ? "Loading..." : "Reveal"}
                </Button>
              </div>
            ) : (
              <div className="space-y-1.5">
                <Textarea
                  aria-label="Secrets (.env)"
                  placeholder={"API_SECRET=value\nDB_PASSWORD=value"}
                  value={secretText}
                  onChange={(e) => handleSecretTextChange(e.target.value)}
                  spellCheck={false}
                  className="min-h-36 bg-background font-mono text-xs leading-relaxed"
                />
                <div className="flex items-center justify-between gap-2">
                  <p className="text-xs text-muted-foreground">
                    Plain text while editing; masked again after saving.
                  </p>
                  {secretRows.length > 0 ? (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => setSecretTextUnlocked(false)}
                    >
                      <EyeOff className="size-3.5" />
                      Hide
                    </Button>
                  ) : null}
                </div>
              </div>
            )
          ) : secretRows.length === 0 ? (
            <p className="text-sm text-muted-foreground">No secrets stored.</p>
          ) : (
            <div className="space-y-2">
              {secretRows.map((row) => {
                const isRevealed = Boolean(row.isNew) || revealedIds.has(row.id)
                const resolvedVal = resolveSecretValue(row, serverSecrets)
                return (
                  <div
                    key={row.id}
                    className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_auto] items-center gap-2"
                  >
                    {row.isNew ? (
                      <Input
                        aria-label="Secret key"
                        placeholder="SECRET_KEY"
                        value={row.key}
                        onChange={(e) =>
                          updateSecretRow(row.id, "key", e.target.value)
                        }
                        className="h-9 bg-background font-mono text-sm"
                      />
                    ) : (
                      <span
                        title={row.key}
                        className="truncate px-1 font-mono text-sm text-foreground"
                      >
                        {row.key}
                      </span>
                    )}

                    {isRevealed ? (
                      <Input
                        aria-label={`Secret value for ${row.key || "new secret"}`}
                        type="text"
                        placeholder="value"
                        value={resolvedVal}
                        onChange={(e) =>
                          updateSecretRow(row.id, "value", e.target.value)
                        }
                        className="h-9 bg-background font-mono text-sm"
                      />
                    ) : (
                      <div className="flex h-9 items-center rounded-md border border-transparent px-2.5 font-mono text-xs text-muted-foreground">
                        ••••••••
                      </div>
                    )}

                    <div className="flex items-center gap-0.5">
                      {!row.isNew ? (
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          disabled={loadingSecrets}
                          aria-label={
                            isRevealed
                              ? `Hide secret ${row.key}`
                              : `Reveal secret ${row.key}`
                          }
                          onClick={() => void toggleRevealSecret(row)}
                        >
                          {isRevealed ? (
                            <EyeOff className="size-3.5 text-muted-foreground" />
                          ) : (
                            <Eye className="size-3.5 text-muted-foreground" />
                          )}
                        </Button>
                      ) : null}
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        aria-label={`Remove secret ${row.key || "row"}`}
                        onClick={() => removeSecretRow(row.id)}
                      >
                        <Trash2 className="size-3.5 text-muted-foreground" />
                      </Button>
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </section>
      ) : null}
    </div>
  )
}
