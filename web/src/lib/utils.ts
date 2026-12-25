export { cn } from "cn"

export async function copyToClipboard(text: string): Promise<boolean> {
  if (window.isSecureContext && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // Fall through to execCommand fallback.
    }
  }

  // Mount inside any active modal dialog so focus-trapping / inert body roots do not block selection.
  const prevFocus =
    document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null
  const container = prevFocus?.closest("[role='dialog']") ?? document.body
  const el = document.createElement("textarea")
  el.value = text
  el.setAttribute("readonly", "")
  el.style.cssText =
    "position:fixed;top:0;left:0;width:1px;height:1px;padding:0;border:0;opacity:0;pointer-events:none;"
  container.appendChild(el)

  let ok = false
  try {
    el.focus({ preventScroll: true })
    el.select()
    el.setSelectionRange(0, text.length)
    ok = document.execCommand("copy")
  } catch {
    ok = false
  } finally {
    container.removeChild(el)
    prevFocus?.focus({ preventScroll: true })
  }
  return ok
}
