import { createInstance, type Resource } from "i18next"
import { initReactI18next } from "react-i18next"
import en from "./locales/en.json"
import zhCN from "./locales/zh-CN.json"

export const locales = [
  { code: "en", label: "English", translation: en },
  { code: "zh-CN", label: "简体中文", translation: zhCN },
] as const satisfies readonly {
  code: string
  label: string
  translation: typeof en
}[]

export type Language = (typeof locales)[number]["code"]

export const fallbackLanguage: Language = "en"
export const LANGUAGE_STORAGE_KEY = "lane.language"

export function matchLanguage(
  candidate: string | null | undefined,
): Language | null {
  if (!candidate) return null
  const normalized = candidate.trim().toLowerCase()
  if (!normalized) return null

  const exact = locales.find((l) => l.code.toLowerCase() === normalized)
  if (exact) return exact.code

  const primary = normalized.split("-")[0]
  if (!primary) return null
  const prefix = locales.find(
    (l) => l.code.toLowerCase().split("-")[0] === primary,
  )
  return prefix ? prefix.code : null
}

function readStoredLanguage(): Language | null {
  if (typeof window === "undefined") return null
  try {
    return matchLanguage(window.localStorage.getItem(LANGUAGE_STORAGE_KEY))
  } catch {
    return null
  }
}

export function resolveInitialLanguage(): Language {
  const stored = readStoredLanguage()
  if (stored) return stored

  if (typeof navigator !== "undefined") {
    if (Array.isArray(navigator.languages)) {
      for (const lang of navigator.languages) {
        const matched = matchLanguage(lang)
        if (matched) return matched
      }
    }
    const matched = matchLanguage(navigator.language)
    if (matched) return matched
  }

  return fallbackLanguage
}

function syncDocumentLang(lang: string) {
  if (typeof document !== "undefined") {
    document.documentElement.lang = lang
  }
}

const resources: Resource = Object.fromEntries(
  locales.map((l) => [l.code, { translation: l.translation }]),
)

const initialLanguage = resolveInitialLanguage()
const i18n = createInstance()

i18n.on("languageChanged", syncDocumentLang)

void i18n.use(initReactI18next).init({
  resources,
  lng: initialLanguage,
  fallbackLng: fallbackLanguage,
  initAsync: false,
  interpolation: {
    escapeValue: false,
  },
})

syncDocumentLang(i18n.language || initialLanguage)

export async function changeLanguage(language: Language): Promise<void> {
  await i18n.changeLanguage(language)
  try {
    window.localStorage.setItem(LANGUAGE_STORAGE_KEY, language)
  } catch {
    // Private browsing or blocked storage: language still applies for this session.
  }
}

export default i18n
