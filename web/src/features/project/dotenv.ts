export interface KeyValueEntry {
  key: string
  value: string
}

export function parseDotEnv(text: string): KeyValueEntry[] {
  const map = new Map<string, string>()

  for (const rawLine of text.split(/\r?\n/)) {
    const trimmed = rawLine.trim()
    if (!trimmed || trimmed.startsWith("#")) continue

    const line = trimmed.startsWith("export ")
      ? trimmed.slice(7).trimStart()
      : trimmed
    const eqIdx = line.indexOf("=")
    if (eqIdx <= 0) continue

    const key = line.slice(0, eqIdx).trim()
    if (!key) continue

    const rawVal = line.slice(eqIdx + 1).trim()
    let value = rawVal
    if (
      rawVal.length >= 2 &&
      rawVal.startsWith('"') &&
      rawVal.endsWith('"')
    ) {
      value = rawVal
        .slice(1, -1)
        .replace(/\\([nrt"\\])/g, (_, ch: string) => {
          if (ch === "n") return "\n"
          if (ch === "r") return "\r"
          if (ch === "t") return "\t"
          return ch
        })
    } else if (
      rawVal.length >= 2 &&
      rawVal.startsWith("'") &&
      rawVal.endsWith("'")
    ) {
      value = rawVal.slice(1, -1)
    }

    map.set(key, value)
  }

  return Array.from(map.entries()).map(([key, value]) => ({ key, value }))
}

export function formatDotEnv(entries: ReadonlyArray<KeyValueEntry>): string {
  const lines: string[] = []
  for (const entry of entries) {
    const key = entry.key.trim()
    if (!key) continue
    const val = entry.value
    const needsQuotes =
      /[\r\n#]/.test(val) ||
      val !== val.trim() ||
      val.startsWith('"') ||
      val.startsWith("'")
    if (needsQuotes) {
      const escaped = val
        .replace(/\\/g, "\\\\")
        .replace(/"/g, '\\"')
        .replace(/\n/g, "\\n")
        .replace(/\r/g, "\\r")
      lines.push(`${key}="${escaped}"`)
    } else {
      lines.push(`${key}=${val}`)
    }
  }
  return lines.join("\n")
}
