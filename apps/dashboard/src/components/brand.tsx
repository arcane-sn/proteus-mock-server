import { cn } from "@/lib/utils"

/** Proteus mark. Below 48px the inner echo arc drops out and the stroke thickens. */
export function Logo({ size = 28, className }: { size?: number; className?: string }) {
  const small = size < 48
  const stroke = size <= 16 ? 10 : 8.5
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 64 64"
      role="img"
      aria-label="Proteus"
      className={cn("shrink-0 text-primary", className)}
    >
      <rect width="64" height="64" rx={size <= 16 ? 13 : 15} fill="currentColor" />
      {small ? (
        <g transform="translate(10.6 10.6) scale(.66)">
          <path
            d="M23 58V6A18 18 0 0 1 23 42"
            fill="none"
            stroke="#fff"
            strokeWidth={stroke}
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </g>
      ) : (
        <g transform="translate(12.16 12.16) scale(.62)">
          <path
            d="M23 58V6A18 18 0 0 1 23 42"
            fill="none"
            stroke="#fff"
            strokeWidth="7"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
          <path d="M23 17A7 7 0 0 1 23 31" fill="none" stroke="#fff" strokeOpacity=".55" strokeWidth="7" strokeLinecap="round" />
        </g>
      )}
    </svg>
  )
}

export const TAGLINE = "mock HTTP · SSE · WebSocket"

export function Wordmark({ size = 26, tagline = false, className }: { size?: number; tagline?: boolean; className?: string }) {
  return (
    <span className={cn("inline-flex items-center", tagline ? "gap-5" : "gap-2.5", className)}>
      <Logo size={size} />
      <span className="flex flex-col gap-1.5">
        <span
          className="leading-none font-semibold tracking-[-0.035em]"
          style={{ fontSize: tagline ? size * 0.66 : size * 0.73 }}
        >
          proteus
        </span>
        {tagline && <span className="font-mono text-[13px] tracking-[0.04em] text-muted-foreground">{TAGLINE}</span>}
      </span>
    </span>
  )
}
