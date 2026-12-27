import { useRef, type KeyboardEvent } from "react"
import { Sparkles } from "lucide-react"
import { Button } from "@/components/ui/button"
import { starterManifest } from "../templates"
import { manifestFileName, type TargetType } from "../types"

interface ManifestEditorProps {
  projectName: string
  targetType: TargetType
  value: string
  onChange: (next: string) => void
  dirty: boolean
}

export function ManifestEditor({
  projectName,
  targetType,
  value,
  onChange,
  dirty,
}: ManifestEditorProps) {
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  const lines = value.split("\n")
  const lineCount = Math.max(lines.length, 28)
  const fileName = manifestFileName(targetType)

  function handleKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key !== "Tab") return
    e.preventDefault()
    const el = e.currentTarget
    const start = el.selectionStart
    const end = el.selectionEnd
    const next = `${value.slice(0, start)}  ${value.slice(end)}`
    onChange(next)
    requestAnimationFrame(() => {
      el.selectionStart = start + 2
      el.selectionEnd = start + 2
    })
  }

  return (
    <div className="flex h-full min-h-0 flex-col bg-muted/25 dark:bg-zinc-950/60">
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-border/70 px-4 py-2">
        <div className="flex items-center gap-2">
          <span className="font-mono text-sm font-medium text-foreground">
            {fileName}
          </span>
          <span className="text-xs text-muted-foreground">
            {lines.length} lines
          </span>
          {dirty ? (
            <span className="size-1.5 rounded-full bg-amber-500" title="Unsaved" />
          ) : null}
        </div>

        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => onChange(starterManifest(targetType, projectName))}
          className="text-muted-foreground hover:text-foreground"
        >
          <Sparkles className="size-3.5" />
          Template
        </Button>
      </div>

      <div className="relative flex min-h-0 flex-1 overflow-auto">
        <div
          aria-hidden="true"
          className="sticky left-0 shrink-0 select-none border-r border-border/60 bg-muted/20 px-3.5 py-3 text-right font-mono text-xs leading-6 text-muted-foreground/50 dark:bg-zinc-950/40"
        >
          {Array.from({ length: lineCount }, (_, i) => (
            <div key={i + 1}>{i + 1}</div>
          ))}
        </div>

        <textarea
          ref={textareaRef}
          aria-label={fileName}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onKeyDown={handleKeyDown}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          placeholder={
            targetType === "docker_compose"
              ? "# Define your Docker Compose services here..."
              : "# Define your Kubernetes manifests here (separate with ---)..."
          }
          rows={lineCount}
          className="min-h-full w-full flex-1 resize-none bg-transparent px-4 py-3 font-mono text-sm leading-6 text-foreground outline-none placeholder:text-muted-foreground/50"
        />
      </div>
    </div>
  )
}
