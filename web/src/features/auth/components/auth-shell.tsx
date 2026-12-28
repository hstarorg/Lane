import type { ReactNode } from "react"
import { useTranslation } from "react-i18next"
import { LanguageToggle } from "@/components/language-toggle"
import type { SystemInfo } from "../api"

interface AuthShellProps {
  mode: "setup" | "login"
  info: SystemInfo | null
  children: ReactNode
}

export function LaneMark({ className = "size-6" }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden="true"
      className={className}
    >
      <rect
        x="1.5"
        y="1.5"
        width="21"
        height="21"
        rx="5"
        className="fill-foreground"
      />
      <path
        d="M7 6.5V15C7 16.38 8.12 17.5 9.5 17.5H17"
        stroke="currentColor"
        strokeWidth="2.2"
        strokeLinecap="round"
        strokeLinejoin="round"
        className="text-background"
      />
      <path
        d="M11.75 6.5V11.25C11.75 12.08 12.42 12.75 13.25 12.75H17"
        stroke="#14B8A6"
        strokeWidth="2.2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function AuthShell({ mode, info, children }: AuthShellProps) {
  const { t } = useTranslation()

  const railNodes = [
    { name: t("auth.rail.project"), detail: t("auth.rail.projectDetail") },
    { name: t("auth.rail.deploy"), detail: t("auth.rail.deployDetail") },
    { name: t("auth.rail.target"), detail: t("auth.rail.targetDetail") },
  ]

  return (
    <div className="grid min-h-svh bg-background text-foreground lg:grid-cols-[minmax(0,1fr)_minmax(0,460px)]">
      <aside className="relative hidden flex-col justify-between overflow-hidden bg-muted/40 p-10 lg:flex xl:p-14">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 opacity-[0.35] dark:opacity-[0.18]"
          style={{
            backgroundImage:
              "linear-gradient(to right, var(--border) 1px, transparent 1px), linear-gradient(to bottom, var(--border) 1px, transparent 1px)",
            backgroundSize: "40px 40px",
          }}
        />

        <div className="relative flex items-center gap-2.5">
          <LaneMark className="size-7" />
          <span className="text-[15px] font-semibold tracking-tight">Lane</span>
        </div>

        <div className="relative max-w-md space-y-8">
          <div className="space-y-2.5">
            <h2 className="text-2xl leading-snug font-semibold tracking-tight text-foreground">
              {mode === "setup"
                ? t("auth.setupHeadline")
                : t("auth.loginHeadline")}
            </h2>
            <p className="text-sm leading-relaxed text-muted-foreground">
              {mode === "setup" ? t("auth.setupIntro") : t("auth.loginIntro")}
            </p>
          </div>

          <ol className="relative space-y-5 pl-6">
            <span
              aria-hidden="true"
              className="absolute top-2 bottom-2 left-[5px] w-px bg-border"
            />
            {railNodes.map((node, idx) => (
              <li key={idx} className="relative">
                <span
                  aria-hidden="true"
                  className={
                    idx === 1
                      ? "absolute top-1.5 -left-[22px] size-2.5 rounded-full bg-teal-600 ring-4 ring-teal-600/15 dark:bg-teal-400 dark:ring-teal-400/15"
                      : "absolute top-1.5 -left-[22px] size-2.5 rounded-full border border-foreground/30 bg-background"
                  }
                />
                <div className="text-sm font-medium text-foreground">
                  {node.name}
                </div>
                <div className="text-xs leading-relaxed text-muted-foreground">
                  {node.detail}
                </div>
              </li>
            ))}
          </ol>
        </div>

        <div className="relative flex items-center justify-between border-t border-border/70 pt-4 text-xs text-muted-foreground">
          <span>{t("auth.tagline")}</span>
          {mode === "setup" && info?.version ? (
            <span className="font-mono text-foreground/75">{info.version}</span>
          ) : null}
        </div>
      </aside>

      <main className="flex flex-col justify-between bg-background px-6 py-8 sm:px-10 lg:border-l lg:border-border lg:px-12">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2 lg:invisible">
            <LaneMark className="size-6" />
            <span className="text-sm font-semibold tracking-tight">Lane</span>
          </div>
          <div className="flex items-center gap-2">
            {mode === "setup" && info?.version ? (
              <span className="font-mono text-xs text-muted-foreground lg:hidden">
                {info.version}
              </span>
            ) : null}
            <LanguageToggle />
          </div>
        </div>

        <div className="mx-auto my-auto w-full max-w-[340px] py-10">
          {children}
        </div>

        {mode === "setup" ? (
          <p className="mx-auto w-full max-w-[340px] text-xs text-muted-foreground">
            {t("auth.setupFootnote")}
          </p>
        ) : null}
      </main>
    </div>
  )
}
