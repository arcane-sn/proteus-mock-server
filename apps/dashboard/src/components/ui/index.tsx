import { cva, type VariantProps } from "class-variance-authority"
import { Check, ChevronDown, Copy, X } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import type {
  ButtonHTMLAttributes,
  InputHTMLAttributes,
  ReactNode,
  Ref,
  SelectHTMLAttributes,
  TextareaHTMLAttributes,
} from "react"
import { cn } from "@/lib/utils"
import { Logo } from "@/components/brand"

const buttonVariants = cva(
  "inline-flex shrink-0 items-center justify-center gap-2 rounded-lg text-sm font-medium whitespace-nowrap transition-colors disabled:pointer-events-none disabled:opacity-50 cursor-pointer",
  {
    variants: {
      variant: {
        default: "bg-primary text-primary-foreground hover:brightness-110 active:brightness-95",
        outline: "border border-border-strong bg-card text-foreground hover:bg-muted",
        ghost: "text-secondary-foreground hover:bg-muted hover:text-foreground",
        destructive: "bg-destructive text-white hover:brightness-110",
        danger: "border border-destructive/40 text-destructive hover:bg-destructive/10",
        soft: "bg-accent-soft text-accent-text hover:brightness-110",
      },
      size: { default: "h-10 px-4", sm: "h-9 px-3 text-[13px]", icon: "h-10 w-10", lg: "h-12 px-6 text-base" },
    },
    defaultVariants: { variant: "default", size: "default" },
  },
)

export function Button({
  className,
  variant,
  size,
  type = "button",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & VariantProps<typeof buttonVariants>) {
  return <button type={type} className={cn(buttonVariants({ variant, size }), className)} {...props} />
}

const field =
  "w-full rounded-lg border border-border-strong bg-card px-3 text-sm text-foreground placeholder:text-muted-foreground/80 transition-colors hover:border-muted-foreground/50 focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-ring/40 focus-visible:outline-offset-0 disabled:cursor-not-allowed disabled:opacity-50 aria-[invalid=true]:border-destructive"

export function Input({ className, ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return <input className={cn(field, "h-10", className)} {...props} />
}

export function Textarea({
  className,
  ...props
}: TextareaHTMLAttributes<HTMLTextAreaElement> & { ref?: Ref<HTMLTextAreaElement> }) {
  return <textarea className={cn(field, "py-2.5 font-mono text-[13px] leading-relaxed", className)} {...props} />
}

export function Select({ className, ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <div className={cn("relative", className)}>
      <select className={cn(field, "h-10 cursor-pointer appearance-none pr-9")} {...props} />
      <ChevronDown
        size={16}
        className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-muted-foreground"
      />
    </div>
  )
}

export function Label({ children, className, hint }: { children: ReactNode; className?: string; hint?: ReactNode }) {
  return (
    <div className={cn("mb-1.5", className)}>
      <label className="block text-[13px] font-medium text-secondary-foreground">{children}</label>
      {hint && <p className="mt-0.5 text-xs text-muted-foreground">{hint}</p>}
    </div>
  )
}

export function FieldError({ children }: { children?: ReactNode }) {
  if (!children) return null
  return (
    <p role="alert" className="mt-1.5 text-xs text-destructive">
      {children}
    </p>
  )
}

export function Card({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn("rounded-xl border bg-card", className)}>{children}</div>
}

export function Switch({
  checked,
  onChange,
  label,
}: {
  checked: boolean
  onChange: (v: boolean) => void
  label: string
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      title={label}
      onClick={(e) => {
        e.stopPropagation()
        onChange(!checked)
      }}
      className="group -m-2 flex h-11 w-12 shrink-0 cursor-pointer items-center justify-center"
    >
      <span
        className={cn(
          "relative h-[22px] w-10 rounded-full transition-colors",
          checked ? "bg-primary" : "bg-border-strong",
        )}
      >
        <span
          className={cn(
            "absolute top-[3px] left-[3px] h-4 w-4 rounded-full bg-white shadow transition-transform",
            checked && "translate-x-[18px]",
          )}
        />
      </span>
    </button>
  )
}

const methodColors: Record<string, string> = {
  GET: "text-success bg-success/12",
  POST: "text-accent-text bg-accent-soft",
  PUT: "text-warning bg-warning/12",
  PATCH: "text-violet-500 bg-violet-500/12 dark:text-violet-300",
  DELETE: "text-destructive bg-destructive/12",
}

export function MethodBadge({ method, className }: { method: string; className?: string }) {
  return (
    <span
      className={cn(
        "inline-block w-[4.25rem] shrink-0 rounded-md px-1.5 py-1 text-center font-mono text-[11px] leading-none font-semibold tracking-wide",
        methodColors[method] ?? "bg-muted text-muted-foreground",
        className,
      )}
    >
      {method}
    </span>
  )
}

export function StatusBadge({ status, className }: { status: number; className?: string }) {
  const c =
    status === 0 || status >= 500
      ? "text-destructive bg-destructive/12"
      : status >= 400
        ? "text-warning bg-warning/12"
        : status >= 300
          ? "text-accent-text bg-accent-soft"
          : "text-success bg-success/12"
  return (
    <span className={cn("inline-block rounded-md px-1.5 py-1 font-mono text-[11px] leading-none font-semibold", c, className)}>
      {status || "ERR"}
    </span>
  )
}

export function ErrorText({ error }: { error: unknown }) {
  if (!error) return null
  return (
    <p role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
      {error instanceof Error ? error.message : String(error)}
    </p>
  )
}

export function Badge({ children, className, title }: { children: ReactNode; className?: string; title?: string }) {
  return (
    <span
      title={title}
      className={cn(
        "inline-flex items-center gap-1 rounded-md bg-muted px-1.5 py-1 font-mono text-[11px] leading-none text-muted-foreground",
        className,
      )}
    >
      {children}
    </span>
  )
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={cn("anim-pulse rounded-lg bg-muted", className)} />
}

export function Kbd({ children }: { children: ReactNode }) {
  return (
    <kbd className="rounded border border-border-strong bg-muted px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
      {children}
    </kbd>
  )
}

export function EmptyState({
  title,
  children,
  action,
  icon,
  className,
}: {
  title: string
  children?: ReactNode
  action?: ReactNode
  icon?: ReactNode
  className?: string
}) {
  return (
    <div className={cn("flex flex-col items-center px-6 py-14 text-center", className)}>
      {icon ?? <Logo size={56} className="opacity-90" />}
      <h2 className="mt-5 text-lg font-semibold tracking-tight">{title}</h2>
      {children && <p className="mt-1.5 max-w-sm text-sm text-muted-foreground">{children}</p>}
      {action && <div className="mt-5 flex flex-wrap justify-center gap-2">{action}</div>}
    </div>
  )
}

function useEscape(onClose: () => void) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose()
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [onClose])
}

function useLockScroll() {
  useEffect(() => {
    const prev = document.body.style.overflow
    document.body.style.overflow = "hidden"
    return () => {
      document.body.style.overflow = prev
    }
  }, [])
}

/** Centered modal. Esc or a click on the backdrop closes it. */
export function Dialog({
  title,
  onClose,
  children,
  wide,
}: {
  title: string
  onClose: () => void
  children: ReactNode
  wide?: boolean
}) {
  useEscape(onClose)
  useLockScroll()
  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title}
      className="anim-fade-in fixed inset-0 z-50 flex items-end justify-center bg-black/60 p-0 backdrop-blur-[2px] sm:items-center sm:p-4"
      onClick={onClose}
    >
      <div
        className={cn(
          "anim-rise max-h-[90vh] w-full overflow-y-auto rounded-t-xl border border-border-strong bg-card p-5 shadow-2xl sm:rounded-xl",
          wide ? "max-w-2xl" : "max-w-lg",
        )}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="mb-4 flex items-center justify-between gap-3">
          <h2 className="text-lg font-semibold tracking-tight">{title}</h2>
          <Button variant="ghost" size="icon" onClick={onClose} aria-label="Close" className="-mr-2">
            <X size={18} />
          </Button>
        </div>
        {children}
      </div>
    </div>
  )
}

/** Side drawer. `footer` stays pinned at the bottom while the body scrolls. */
export function Drawer({
  title,
  subtitle,
  onClose,
  children,
  footer,
  width = "max-w-2xl",
}: {
  title: ReactNode
  subtitle?: ReactNode
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
  width?: string
}) {
  useEscape(onClose)
  useLockScroll()
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => ref.current?.focus(), [])
  return (
    <div className="anim-fade-in fixed inset-0 z-50 bg-black/60 backdrop-blur-[2px]" onClick={onClose}>
      <div
        ref={ref}
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-label={typeof title === "string" ? title : "Details"}
        className={cn(
          "anim-slide-in absolute inset-y-0 right-0 flex w-full flex-col border-l border-border-strong bg-background shadow-2xl outline-none",
          width,
        )}
        onClick={(e) => e.stopPropagation()}
      >
        <header className="flex shrink-0 items-center gap-3 border-b bg-card px-5 py-3.5">
          <div className="min-w-0 flex-1">
            <h2 className="truncate text-base font-semibold tracking-tight">{title}</h2>
            {subtitle && <div className="mt-0.5 truncate text-xs text-muted-foreground">{subtitle}</div>}
          </div>
          <Button variant="ghost" size="icon" onClick={onClose} aria-label="Close panel" className="-mr-2">
            <X size={18} />
          </Button>
        </header>
        <div className="min-h-0 flex-1 overflow-y-auto">{children}</div>
        {footer && <footer className="shrink-0 border-t bg-card px-5 py-3">{footer}</footer>}
      </div>
    </div>
  )
}

/** Titled form section; `collapsible` renders it as a closed-by-default disclosure. */
export function Section({
  title,
  description,
  children,
  collapsible,
  defaultOpen = false,
  summary,
}: {
  title: string
  description?: ReactNode
  children: ReactNode
  collapsible?: boolean
  defaultOpen?: boolean
  summary?: ReactNode
}) {
  if (collapsible) {
    return (
      <details open={defaultOpen} className="group rounded-xl border bg-card">
        <summary className="flex min-h-12 list-none items-center gap-3 px-4 py-3 [&::-webkit-details-marker]:hidden">
          <ChevronDown size={16} className="shrink-0 text-muted-foreground transition-transform group-open:rotate-180" />
          <span className="text-sm font-semibold">{title}</span>
          {summary && <span className="ml-auto flex items-center gap-1.5">{summary}</span>}
        </summary>
        <div className="space-y-4 border-t px-4 py-4">
          {description && <p className="text-xs text-muted-foreground">{description}</p>}
          {children}
        </div>
      </details>
    )
  }
  return (
    <section className="rounded-xl border bg-card">
      <div className="border-b px-4 py-3">
        <h3 className="text-sm font-semibold">{title}</h3>
        {description && <p className="mt-0.5 text-xs text-muted-foreground">{description}</p>}
      </div>
      <div className="space-y-4 px-4 py-4">{children}</div>
    </section>
  )
}

export function CopyButton({ text, label = "Copy", className }: { text: string; label?: string; className?: string }) {
  const [done, setDone] = useState(false)
  return (
    <button
      type="button"
      className={cn(
        "inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-md px-2 text-xs text-muted-foreground transition-colors hover:bg-muted hover:text-foreground",
        className,
      )}
      onClick={() => {
        navigator.clipboard?.writeText(text)
        setDone(true)
        setTimeout(() => setDone(false), 1500)
      }}
    >
      {done ? <Check size={13} className="text-success" /> : <Copy size={13} />}
      {done ? "Copied" : label}
    </button>
  )
}

export function CopyBlock({ label, text }: { label: string; text: string }) {
  return (
    <div className="overflow-hidden rounded-lg border bg-background">
      <div className="flex items-center justify-between border-b bg-muted/50 px-3 py-1">
        <span className="font-mono text-[11px] tracking-wide text-muted-foreground uppercase">{label}</span>
        <CopyButton text={text} />
      </div>
      <pre className="overflow-x-auto p-3 text-xs leading-relaxed text-secondary-foreground">{text}</pre>
    </div>
  )
}

export function LiveDot({ on, className }: { on: boolean; className?: string }) {
  return (
    <span className={cn("relative inline-flex h-2 w-2", className)}>
      {on && <span className="anim-ping absolute inset-0 rounded-full bg-success" />}
      <span className={cn("relative h-2 w-2 rounded-full", on ? "bg-success" : "bg-muted-foreground/50")} />
    </span>
  )
}
