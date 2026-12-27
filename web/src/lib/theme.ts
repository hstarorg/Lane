export type Theme = "light" | "dark"

const STORAGE_KEY = "lane-theme"

export function getStoredTheme(): Theme | null {
  try {
    const val = localStorage.getItem(STORAGE_KEY)
    return val === "dark" || val === "light" ? val : null
  } catch {
    return null
  }
}

export function resolveTheme(): Theme {
  const stored = getStoredTheme()
  if (stored) return stored
  if (
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-color-scheme: dark)").matches
  ) {
    return "dark"
  }
  return "light"
}

export function applyTheme(theme: Theme): void {
  const root = document.documentElement
  root.classList.toggle("dark", theme === "dark")
  try {
    localStorage.setItem(STORAGE_KEY, theme)
  } catch {
    // Ignore storage errors in restricted contexts.
  }
}

export function initTheme(): Theme {
  const theme = resolveTheme()
  document.documentElement.classList.toggle("dark", theme === "dark")
  return theme
}
