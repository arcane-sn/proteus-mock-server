import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

// Re-indents JSON by moving whitespace only, so {{placeholders}} (quoted or not)
// and big numbers survive. Returns null when the text is not JSON.
export function formatJson(text: string): string | null {
  try {
    JSON.parse(text.replace(/\{\{[^{}]*\}\}/g, "0"))
  } catch {
    return null
  }
  const tokens = text.match(/"(?:\\.|[^"\\])*"|\{\{[^{}]*\}\}|[{}[\]:,]|[^\s"{}[\]:,]+/g) ?? []
  let out = ""
  let depth = 0
  const newline = () => "\n" + "  ".repeat(depth)
  tokens.forEach((t, i) => {
    if (t === "{" || t === "[") {
      depth++
      out += t
      if (tokens[i + 1] !== "}" && tokens[i + 1] !== "]") out += newline()
    } else if (t === "}" || t === "]") {
      depth--
      if (tokens[i - 1] !== "{" && tokens[i - 1] !== "[") out += newline()
      out += t
    } else if (t === ",") out += t + newline()
    else if (t === ":") out += ": "
    else out += t
  })
  return out
}
