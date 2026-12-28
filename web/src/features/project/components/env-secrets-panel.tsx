import { useState } from "react"
import { Plus, Trash2 } from "lucide-react"
import { cn } from "cn"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { formatDotEnv, parseDotEnv } from "../dotenv"
import type { TargetType } from "../types"

export interface EnvRow {
  id: string
  key: string
  value: string
}

type EditorMode = "form" | "text"

interface EnvSecretsPanelProps {
  projectName: string
  targetType: TargetType
  envRows: EnvRow[]
  onEnvRowsChange: (next: EnvRow[]) => void
  resetVersion: number
}

function ModeToggle({
  mode,
  onChange,
  label,
  formLabel,
  dotEnvLabel,
}: {
  mode: EditorMode
  onChange: (next: EditorMode) => void
  label: string
  formLabel: string
  dotEnvLabel: string
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className="inline-flex items-center rounded-md border border-border bg-muted/40 p-0.5 text-xs"
    >
      {(
        [
          { id: "form", text: formLabel },
          { id: "text", text: dotEnvLabel },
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
              "cursor-pointer rounded px-2 py-0.5 font-medium transition-colors",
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
  projectName,
  targetType,
  envRows,
  onEnvRowsChange,
  resetVersion,
}: EnvSecretsPanelProps) {
  const { t } = useTranslation()
  const [envMode, setEnvMode] = useState<EditorMode>("text")
  const [envText, setEnvText] = useState(() => formatDotEnv(envRows))

  const [prevResetVersion, setPrevResetVersion] = useState(resetVersion)
  if (prevResetVersion !== resetVersion) {
    setPrevResetVersion(resetVersion)
    setEnvText(formatDotEnv(envRows))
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
        id: `env-txt-${idx}-${entry.key}`,
        key: entry.key,
        value: entry.value,
      })),
    )
  }

  function addEnvRow() {
    const id = `env-new-${Date.now()}-${Math.random()}`
    onEnvRowsChange([...envRows, { id, key: "", value: "" }])
  }

  function updateEnvRow(id: string, field: "key" | "value", val: string) {
    onEnvRowsChange(
      envRows.map((row) => (row.id === id ? { ...row, [field]: val } : row)),
    )
  }

  function removeEnvRow(id: string) {
    onEnvRowsChange(envRows.filter((row) => row.id !== id))
  }

  const validEnvCount = envRows.filter((r) => r.key.trim() !== "").length

  return (
    <section className="flex h-full min-h-0 flex-col overflow-hidden rounded-xl border border-border/80 bg-card shadow-2xs">
      <div className="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-border/70 px-3.5">
        <div className="flex items-center gap-1.5">
          <h2 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
            {t("projects.editor.envTitle")}
          </h2>
          <span className="rounded-full bg-muted px-1.5 py-0.5 font-mono text-[10px] font-medium tabular-nums text-muted-foreground">
            {validEnvCount}
          </span>
        </div>
        <ModeToggle
          mode={envMode}
          onChange={handleEnvModeChange}
          label={t("projects.editor.envModeAria")}
          formLabel={t("projects.editor.modeForm")}
          dotEnvLabel={t("projects.editor.modeDotEnv")}
        />
      </div>

      {envMode === "text" ? (
        <textarea
          aria-label={t("projects.editor.envTextareaAria")}
          placeholder={"LOG_LEVEL=info\nPORT=8080"}
          value={envText}
          onChange={(e) => handleEnvTextChange(e.target.value)}
          spellCheck={false}
          className="min-h-0 w-full flex-1 resize-none border-0 bg-transparent px-3.5 py-3 font-mono text-[13px] leading-6 text-foreground placeholder:text-muted-foreground/55 focus:outline-none"
        />
      ) : (
        <div className="min-h-0 flex-1 overflow-y-auto p-3">
          {envRows.length > 0 ? (
            <div className="space-y-2">
              <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)_1.75rem] items-center gap-2 px-0.5 text-[10px] font-semibold tracking-wider text-muted-foreground/80 uppercase">
                <span>{t("projects.editor.keyHeader")}</span>
                <span>{t("projects.editor.valueHeader")}</span>
                <span />
              </div>
              {envRows.map((row) => (
                <div
                  key={row.id}
                  className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)_1.75rem] items-center gap-2"
                >
                  <Input
                    aria-label={t("projects.editor.varNameAria")}
                    placeholder="KEY"
                    value={row.key}
                    onChange={(e) =>
                      updateEnvRow(row.id, "key", e.target.value)
                    }
                    className="h-8 bg-background font-mono text-xs"
                  />
                  <Input
                    aria-label={t("projects.editor.varValueAria")}
                    placeholder="value"
                    value={row.value}
                    onChange={(e) =>
                      updateEnvRow(row.id, "value", e.target.value)
                    }
                    className="h-8 bg-background font-mono text-xs"
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t("projects.editor.removeVarAria", {
                      name: row.key || "variable",
                    })}
                    onClick={() => removeEnvRow(row.id)}
                    className="size-7 text-muted-foreground hover:text-destructive"
                  >
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
              ))}
            </div>
          ) : (
            <p className="px-0.5 py-2 text-xs text-muted-foreground">
              {t("projects.editor.emptyEnv")}
            </p>
          )}

          <button
            type="button"
            onClick={addEnvRow}
            className="mt-2.5 inline-flex h-8 w-full cursor-pointer items-center justify-center gap-1.5 rounded-lg border border-dashed border-border text-xs font-medium text-muted-foreground transition-colors hover:border-foreground/30 hover:bg-muted/40 hover:text-foreground"
          >
            <Plus className="size-3.5" />
            {t("projects.editor.addVariable")}
          </button>
        </div>
      )}

      <div className="flex h-8 shrink-0 items-center justify-between gap-2 border-t border-border/60 bg-muted/25 px-3.5 text-[11px] text-muted-foreground">
        {targetType === "kubernetes" ? (
          <span className="truncate">
            {t("projects.editor.k8sFooterBefore")}{" "}
            <span className="font-mono text-foreground/80">
              {projectName}-env
            </span>
            {t("projects.editor.k8sFooterAfter")
              ? ` ${t("projects.editor.k8sFooterAfter")}`
              : ""}
          </span>
        ) : envMode === "text" ? (
          <span>
            {t("projects.editor.dotEnvFooterBefore")}{" "}
            <span className="font-mono">KEY=value</span>{" "}
            {t("projects.editor.dotEnvFooterMiddle")}{" "}
            <span className="font-mono">#</span>{" "}
            {t("projects.editor.dotEnvFooterAfter")}
          </span>
        ) : (
          <span>{t("projects.editor.formFooter")}</span>
        )}
      </div>
    </section>
  )
}
