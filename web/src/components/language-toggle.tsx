import { Check, Languages } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { changeLanguage, locales } from "@/i18n"

export function LanguageToggle() {
  const { t, i18n } = useTranslation()
  const current = i18n.resolvedLanguage ?? i18n.language

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={t("nav.switchLanguage")}
            title={t("nav.switchLanguage")}
          />
        }
      >
        <Languages className="size-4" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-36">
        {locales.map((locale) => {
          const active = current === locale.code
          return (
            <DropdownMenuItem
              key={locale.code}
              onClick={() => void changeLanguage(locale.code)}
              className="flex items-center justify-between gap-2"
            >
              <span>{locale.label}</span>
              {active ? (
                <Check className="size-3.5 text-teal-600 dark:text-teal-400" />
              ) : null}
            </DropdownMenuItem>
          )
        })}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
