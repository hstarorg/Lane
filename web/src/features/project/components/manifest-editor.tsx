import { useRef, type KeyboardEvent } from "react"
import { FileCode2, Sparkles } from "lucide-react"
import { Button } from "@/components/ui/button"
import { starterManifest } from "../templates"
import { manifestFileName, type TargetType } from "../types"

const BUILTIN_VARS = ["${PROJECT_NAME}", "${RELEASE_ID}", "${VERSION}"] as const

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

  function insertVariable(token: string) {
    const el = textareaRef.current
    if (!el) {
      onChange(value + token)
      return
    }
    const start = el.selectionStart
    const end = el.selectionEnd
    const next = `${value.slice(0, start)}${token}${value.slice(end)}`
    onChange(next)
    requestAnimationFrame(() => {
      el.focus()
      el.selectionStart = start + token.length
      el.selectionEnd = start + token.length
    })
  }

  return (
    <div className="flex h-full min-h-0 flex-col bg-zinc-950">
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-zinc-800 bg-zinc-900/90 px-4 py-2">
        <div className="flex items-center gap-2">
          <FileCode2 className="size-3.5 text-zinc-400" />
          <span className="font-mono text-xs font-medium text-zinc-100">
            {fileName}
          </span>
          <span className="text-xs text-zinc-500">
            {lines.length} {lines.length === 1 ? "line" : "lines"}
          </span>
          {dirty ? (
            <span className="rounded bg-amber-500/20 px-1.5 py-0.5 text-[11px] font-medium text-amber-300">
              Unsaved
            </span>
          ) : null}
        </div>

        <Button
          type="button"
          variant="ghost"
          size="xs"
          onClick={() => onChange(starterManifest(targetType, projectName))}
          className="text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100"
        >
          <Sparkles className="size-3" />
          Insert starter template
        </Button>
      </div>

      <div className="relative flex min-h-0 flex-1 overflow-auto bg-zinc-950 text-zinc-100">
        <div
          aria-hidden="true"
          className="sticky left-0 shrink-0 select-none border-r border-zinc-800/80 bg-zinc-950 px-3 py-3 text-right font-mono text-xs leading-6 text-zinc-600"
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
          className="min-h-full w-full flex-1 resize-none bg-transparent px-4 py-3 font-mono text-[13px] leading-6 text-zinc-100 outline-none placeholder:text-zinc-600"
        />
      </div>

      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t border-zinc-800 bg-zinc-900/80 px-4 py-1.5 text-xs text-zinc-400">
        <div className="flex flex-wrap items-center gap-1.5">
          <span>Variables:</span>
          {BUILTIN_VARS.map((token) => (
            <button
              key={token}
              type="button"
              onClick={() => insertVariable(token)}
              title={`Insert ${token}`}
              className="rounded border border-zinc-700 bg-zinc-900 px-1.5 py-0.5 font-mono text-[11px] text-zinc-200 transition-colors hover:border-zinc-500 hover:bg-zinc-800"
            >
              {token}
            </button>
          ))}
        </div>
        <span className="text-[11px] text-zinc-500">Tab = 2 spaces</span>
      </div>
    </div>
  )
}
