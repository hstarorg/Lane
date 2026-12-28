import { useEffect, useRef } from "react"
import {
  defaultKeymap,
  history,
  historyKeymap,
  indentWithTab,
} from "@codemirror/commands"
import { yaml } from "@codemirror/lang-yaml"
import {
  bracketMatching,
  foldGutter,
  foldKeymap,
  HighlightStyle,
  indentUnit,
  syntaxHighlighting,
} from "@codemirror/language"
import { EditorState } from "@codemirror/state"
import {
  EditorView,
  highlightActiveLine,
  highlightActiveLineGutter,
  keymap,
  lineNumbers,
  placeholder as cmPlaceholder,
} from "@codemirror/view"
import { tags } from "@lezer/highlight"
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

const yamlHighlightStyle = HighlightStyle.define([
  { tag: [tags.propertyName, tags.definition(tags.propertyName)], color: "var(--syntax-key)" },
  { tag: [tags.string, tags.special(tags.string)], color: "var(--syntax-string)" },
  { tag: [tags.number, tags.bool, tags.null], color: "var(--syntax-number)" },
  { tag: [tags.keyword, tags.atom, tags.meta], color: "var(--syntax-keyword)" },
  { tag: tags.comment, color: "var(--syntax-comment)", fontStyle: "italic" },
])

const laneEditorTheme = EditorView.theme({
  "&": {
    height: "100%",
    fontSize: "13px",
    backgroundColor: "transparent",
    color: "var(--foreground)",
  },
  ".cm-scroller": {
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace",
    lineHeight: "1.6",
    overflow: "auto",
  },
  ".cm-content": {
    padding: "12px 0",
    caretColor: "var(--foreground)",
  },
  ".cm-line": {
    padding: "0 14px",
  },
  ".cm-gutters": {
    backgroundColor: "transparent",
    color: "var(--muted-foreground)",
    borderRight: "1px solid var(--border)",
    paddingLeft: "4px",
    paddingRight: "4px",
    userSelect: "none",
  },
  ".cm-lineNumbers .cm-gutterElement": {
    minWidth: "2.25rem",
    opacity: "0.55",
    fontSize: "12px",
  },
  ".cm-foldGutter .cm-gutterElement": {
    opacity: "0.55",
  },
  ".cm-activeLine": {
    backgroundColor: "color-mix(in oklab, var(--muted) 55%, transparent)",
  },
  ".cm-activeLineGutter": {
    backgroundColor: "color-mix(in oklab, var(--muted) 55%, transparent)",
    color: "var(--foreground)",
  },
  "&.cm-focused": {
    outline: "none",
  },
  "&.cm-focused .cm-cursor": {
    borderLeftColor: "var(--foreground)",
  },
  ".cm-selectionBackground, ::selection": {
    backgroundColor: "color-mix(in oklab, var(--foreground) 15%, transparent)",
  },
  "&.cm-focused .cm-selectionBackground": {
    backgroundColor: "color-mix(in oklab, var(--foreground) 18%, transparent)",
  },
  ".cm-placeholder": {
    color: "var(--muted-foreground)",
    opacity: "0.55",
  },
})

export function ManifestEditor({
  projectName,
  targetType,
  value,
  onChange,
  dirty,
}: ManifestEditorProps) {
  const hostRef = useRef<HTMLDivElement>(null)
  const viewRef = useRef<EditorView | null>(null)
  const onChangeRef = useRef(onChange)
  const initialValueRef = useRef(value)

  useEffect(() => {
    onChangeRef.current = onChange
    initialValueRef.current = value
  }, [onChange, value])

  const lineCount = value ? value.split("\n").length : 0
  const fileName = manifestFileName(targetType)
  const placeholderText =
    targetType === "docker_compose"
      ? "# Define your Docker Compose services here..."
      : "# Define your Kubernetes manifests here (separate with ---)..."

  useEffect(() => {
    const host = hostRef.current
    if (!host) return

    const state = EditorState.create({
      doc: initialValueRef.current,
      extensions: [
        lineNumbers(),
        highlightActiveLineGutter(),
        highlightActiveLine(),
        history(),
        foldGutter(),
        bracketMatching(),
        indentUnit.of("  "),
        yaml(),
        syntaxHighlighting(yamlHighlightStyle),
        laneEditorTheme,
        cmPlaceholder(placeholderText),
        EditorView.contentAttributes.of({ "aria-label": fileName }),
        keymap.of([
          ...defaultKeymap,
          ...historyKeymap,
          ...foldKeymap,
          indentWithTab,
        ]),
        EditorView.updateListener.of((update) => {
          if (!update.docChanged) return
          onChangeRef.current(update.state.doc.toString())
        }),
      ],
    })

    const view = new EditorView({ state, parent: host })
    viewRef.current = view
    return () => {
      view.destroy()
      viewRef.current = null
    }
  }, [fileName, placeholderText])

  useEffect(() => {
    const view = viewRef.current
    if (!view) return
    const current = view.state.doc.toString()
    if (current === value) return
    view.dispatch({
      changes: { from: 0, to: current.length, insert: value },
    })
  }, [value])

  return (
    <div className="flex h-full min-h-0 flex-col bg-muted/20 dark:bg-zinc-950/60">
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-border/70 px-4 py-1.5">
        <div className="flex items-center gap-2">
          <span className="font-mono text-xs font-medium text-foreground">
            {fileName}
          </span>
          <span className="text-xs text-muted-foreground">
            {lineCount} lines
          </span>
          {dirty ? (
            <span
              className="size-1.5 rounded-full bg-amber-500"
              title="Unsaved"
            />
          ) : null}
        </div>

        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => onChange(starterManifest(targetType, projectName))}
          className="h-7 px-2 text-xs text-muted-foreground hover:text-foreground"
        >
          <Sparkles className="size-3.5" />
          Template
        </Button>
      </div>

      <div ref={hostRef} className="min-h-0 flex-1 overflow-hidden" />
    </div>
  )
}
