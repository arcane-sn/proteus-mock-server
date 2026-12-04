import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react"
import { AlertTriangle, CheckCircle2, Info, X, XCircle } from "lucide-react"
import { cn } from "@/lib/utils"
import { Button } from "@/components/ui"

type ToastKind = "success" | "error" | "info"
type ToastItem = { id: number; kind: ToastKind; text: string }
type ConfirmOpts = { title: string; message?: ReactNode; confirmLabel?: string; danger?: boolean }

const ToastCtx = createContext<(text: string, kind?: ToastKind) => void>(() => {})
const ConfirmCtx = createContext<(o: ConfirmOpts) => Promise<boolean>>(() => Promise.resolve(false))

export const useToast = () => useContext(ToastCtx)
export const useConfirm = () => useContext(ConfirmCtx)

const icons = { success: CheckCircle2, error: XCircle, info: Info }
const tone = { success: "text-success", error: "text-destructive", info: "text-accent-text" }

export function FeedbackProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([])
  const [ask, setAsk] = useState<(ConfirmOpts & { resolve: (v: boolean) => void }) | null>(null)
  const nextId = useRef(1)

  const toast = useCallback((text: string, kind: ToastKind = "success") => {
    const id = nextId.current++
    setToasts((t) => [...t.slice(-3), { id, kind, text }])
    setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), kind === "error" ? 6000 : 3200)
  }, [])

  const confirm = useCallback(
    (o: ConfirmOpts) => new Promise<boolean>((resolve) => setAsk({ ...o, resolve })),
    [],
  )
  const close = (v: boolean) => {
    ask?.resolve(v)
    setAsk(null)
  }

  useEffect(() => {
    if (!ask) return
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && close(false)
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  })

  return (
    <ToastCtx.Provider value={toast}>
      <ConfirmCtx.Provider value={confirm}>
        {children}
        <div
          aria-live="polite"
          className="pointer-events-none fixed right-4 bottom-4 z-[70] flex w-[min(24rem,calc(100vw-2rem))] flex-col gap-2"
        >
          {toasts.map((t) => {
            const Icon = icons[t.kind]
            return (
              <div
                key={t.id}
                role={t.kind === "error" ? "alert" : "status"}
                className="anim-rise pointer-events-auto flex items-start gap-3 rounded-lg border border-border-strong bg-card px-3.5 py-3 text-sm shadow-lg"
              >
                <Icon size={18} className={cn("mt-px shrink-0", tone[t.kind])} />
                <span className="min-w-0 flex-1 break-words">{t.text}</span>
                <button
                  aria-label="Dismiss"
                  className="-m-1 p-1 text-muted-foreground hover:text-foreground"
                  onClick={() => setToasts((x) => x.filter((i) => i.id !== t.id))}
                >
                  <X size={14} />
                </button>
              </div>
            )
          })}
        </div>
        {ask && (
          <div
            role="alertdialog"
            aria-modal="true"
            aria-label={ask.title}
            className="anim-fade-in fixed inset-0 z-[60] flex items-center justify-center bg-black/60 p-4 backdrop-blur-[2px]"
            onClick={() => close(false)}
          >
            <div
              className="anim-rise w-full max-w-sm rounded-xl border border-border-strong bg-card p-5 shadow-2xl"
              onClick={(e) => e.stopPropagation()}
            >
              <div className="flex gap-3">
                <span
                  className={cn(
                    "flex h-9 w-9 shrink-0 items-center justify-center rounded-full",
                    ask.danger ? "bg-destructive/15 text-destructive" : "bg-accent-soft text-accent-text",
                  )}
                >
                  <AlertTriangle size={18} />
                </span>
                <div>
                  <h2 className="font-semibold">{ask.title}</h2>
                  {ask.message && <p className="mt-1 text-sm text-muted-foreground">{ask.message}</p>}
                </div>
              </div>
              <div className="mt-5 flex justify-end gap-2">
                <Button variant="outline" onClick={() => close(false)}>
                  Cancel
                </Button>
                <Button variant={ask.danger ? "destructive" : "default"} autoFocus onClick={() => close(true)}>
                  {ask.confirmLabel ?? "Confirm"}
                </Button>
              </div>
            </div>
          </div>
        )}
      </ConfirmCtx.Provider>
    </ToastCtx.Provider>
  )
}
