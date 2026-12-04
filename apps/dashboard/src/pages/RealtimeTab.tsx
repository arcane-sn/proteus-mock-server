import { useEffect, useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { CheckCircle2, ChevronsRight, Pencil, Play, Plus, Radio, Send, Trash2, X, XCircle, Zap } from "lucide-react"
import { channelsApi, type Channel, type SeqStep, type SequenceTemplate } from "@/lib/api"
import { cn } from "@/lib/utils"
import {
  Badge,
  Button,
  Card,
  CopyBlock,
  Dialog,
  EmptyState,
  ErrorText,
  Input,
  Kbd,
  Label,
  LiveDot,
  Skeleton,
  Switch,
  Textarea,
} from "@/components/ui"
import { useConfirm, useToast } from "@/components/feedback"

const pretty = (v: unknown) => (typeof v === "string" ? v : JSON.stringify(v, null, 2))

function validJson(text: string): string | null {
  try {
    JSON.parse(text)
    return null
  } catch (e) {
    return e instanceof Error ? e.message : "Invalid JSON"
  }
}

export function RealtimeTab({ projectId }: { projectId: string }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [selected, setSelected] = useState<string | null>(null)
  const [dialog, setDialog] = useState<"new" | "edit" | null>(null)
  const channels = useQuery({
    queryKey: ["channels", projectId],
    queryFn: () => channelsApi.list(projectId),
    refetchInterval: 3000,
  })
  const refresh = () => qc.invalidateQueries({ queryKey: ["channels", projectId] })
  const toggle = useMutation({
    mutationFn: (c: Channel) =>
      channelsApi.update(projectId, c.id, { name: c.name, path: c.path, description: c.description, enabled: !c.enabled }),
    onSuccess: refresh,
    onError: (e) => toast(e instanceof Error ? e.message : "Could not update channel", "error"),
  })
  const list = channels.data ?? []
  const current = list.find((c) => c.id === selected) ?? list[0] ?? null

  if (channels.isLoading) {
    return (
      <div className="grid gap-4 lg:grid-cols-[18rem_1fr]">
        <Skeleton className="h-64" />
        <Skeleton className="h-96" />
      </div>
    )
  }

  if (list.length === 0) {
    return (
      <Card>
        <EmptyState
          icon={
            <span className="flex h-14 w-14 items-center justify-center rounded-2xl bg-accent-soft text-accent-text">
              <Radio size={28} />
            </span>
          }
          title="Push realtime events to your frontend"
          action={
            <Button size="lg" onClick={() => setDialog("new")}>
              <Plus size={18} /> Create a channel
            </Button>
          }
        >
          A channel is a live stream your app connects to over SSE or WebSocket. You then send events — like a payment succeeding — from here
          and watch them arrive.
        </EmptyState>
        {dialog === "new" && (
          <ChannelDialog
            projectId={projectId}
            onClose={() => setDialog(null)}
            onDone={(c) => {
              toast("Channel created")
              refresh()
              setSelected(c.id)
              setDialog(null)
            }}
          />
        )}
      </Card>
    )
  }

  return (
    <div className="grid items-start gap-4 lg:grid-cols-[17rem_minmax(0,1fr)]">
      <aside className="rounded-xl border bg-card lg:sticky lg:top-36">
        <div className="flex items-center justify-between border-b px-3 py-2">
          <span className="px-1 text-xs font-medium tracking-wide text-muted-foreground uppercase">Channels</span>
          <Button size="sm" variant="soft" onClick={() => setDialog("new")}>
            <Plus size={14} /> New
          </Button>
        </div>
        <ul className="max-h-72 overflow-y-auto p-1.5 lg:max-h-[60vh]">
          {list.map((c) => {
            const n = c.clients.sse + c.clients.websocket
            return (
              <li key={c.id}>
                <div
                  className={cn(
                    "flex min-h-14 items-center gap-2.5 rounded-lg pr-4 pl-2.5 transition-colors",
                    current?.id === c.id ? "bg-accent-soft" : "hover:bg-muted",
                  )}
                >
                  <button
                    type="button"
                    aria-current={current?.id === c.id}
                    onClick={() => setSelected(c.id)}
                    className={cn("flex min-w-0 flex-1 items-center gap-2.5 py-2 text-left", !c.enabled && "opacity-55")}
                  >
                    <LiveDot on={n > 0} />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium">{c.name}</span>
                      <span className="block truncate font-mono text-[11px] text-muted-foreground">/{c.path}</span>
                    </span>
                    <Badge title="Connected clients">{n}</Badge>
                  </button>
                  <Switch checked={c.enabled} label={`${c.enabled ? "Disable" : "Enable"} ${c.name}`} onChange={() => toggle.mutate(c)} />
                </div>
              </li>
            )
          })}
        </ul>
      </aside>

      {current && (
        <Console
          key={current.id}
          projectId={projectId}
          channel={current}
          onEdit={() => setDialog("edit")}
          onDeleted={() => {
            refresh()
            setSelected(null)
          }}
        />
      )}

      {dialog && (
        <ChannelDialog
          projectId={projectId}
          channel={dialog === "edit" ? (current ?? undefined) : undefined}
          onClose={() => setDialog(null)}
          onDone={(c) => {
            toast(dialog === "edit" ? "Channel saved" : "Channel created")
            refresh()
            setSelected(c.id)
            setDialog(null)
          }}
        />
      )}
    </div>
  )
}

function ChannelDialog({
  projectId,
  channel,
  onDone,
  onClose,
}: {
  projectId: string
  channel?: Channel
  onDone: (c: Channel) => void
  onClose: () => void
}) {
  const [name, setName] = useState(channel?.name ?? "Payment notifications")
  const [path, setPath] = useState(channel?.path ?? "payments")
  const clean = path.trim().replace(/^\/+/, "")
  const save = useMutation({
    mutationFn: () => {
      const input = { name: name.trim(), path: clean, description: channel?.description ?? "", enabled: channel?.enabled ?? true }
      return channel ? channelsApi.update(projectId, channel.id, input) : channelsApi.create(projectId, input)
    },
    onSuccess: onDone,
  })
  return (
    <Dialog title={channel ? "Edit channel" : "New channel"} onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate()
        }}
      >
        <div>
          <Label>Name</Label>
          <Input autoFocus value={name} onChange={(e) => setName(e.target.value)} />
        </div>
        <div>
          <Label hint="Letters, digits, - _ and /">Path</Label>
          <Input className="font-mono" value={path} onChange={(e) => setPath(e.target.value)} />
          <p className="mt-2 font-mono text-[11px] break-all text-muted-foreground">
            /sse/&lt;project&gt;/{clean || "…"} · /ws/&lt;project&gt;/{clean || "…"}
          </p>
        </div>
        <ErrorText error={save.error} />
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={!name.trim() || !clean || save.isPending}>
            {channel ? "Save channel" : "Create channel"}
          </Button>
        </div>
      </form>
    </Dialog>
  )
}

function Pill({ label, n }: { label: string; n: number }) {
  return (
    <span
      className={cn(
        "inline-flex h-8 items-center gap-2 rounded-full border px-3 font-mono text-xs",
        n > 0 ? "border-success/40 bg-success/10 text-success" : "text-muted-foreground",
      )}
    >
      <LiveDot on={n > 0} />
      {label} {n}
    </span>
  )
}

function Console({
  projectId,
  channel,
  onEdit,
  onDeleted,
}: {
  projectId: string
  channel: Channel
  onEdit: () => void
  onDeleted: () => void
}) {
  const qc = useQueryClient()
  const toast = useToast()
  const confirm = useConfirm()
  const [event, setEvent] = useState("payment.success")
  const [data, setData] = useState("{}")
  const [steps, setSteps] = useState<SeqStep[]>([])
  const [lastDelivered, setLastDelivered] = useState<number | null>(null)
  const [snippet, setSnippet] = useState<"sse" | "ws">("sse")

  const templates = useQuery({ queryKey: ["rt-templates"], queryFn: channelsApi.templates, staleTime: Infinity })
  const tpls = templates.data?.events ?? []
  const seqTpls = templates.data?.sequences ?? []
  useEffect(() => {
    // Start from the "success" payment payload once the presets have loaded.
    const t = templates.data?.events.find((x) => x.name === "payment.success")
    if (t) setData(pretty(t.data))
  }, [templates.data])
  const events = useQuery({
    queryKey: ["rt-events", channel.id],
    queryFn: () => channelsApi.events(projectId, channel.id),
    refetchInterval: 3000,
  })
  const jsonError = validJson(data)
  const afterSend = () => qc.invalidateQueries({ queryKey: ["rt-events", channel.id] })

  const send = useMutation({
    mutationFn: () => channelsApi.send(projectId, channel.id, event.trim(), JSON.parse(data)),
    onSuccess: (r) => {
      setLastDelivered(r.delivered)
      toast(`${event.trim()} delivered to ${r.delivered} client${r.delivered === 1 ? "" : "s"}`, r.delivered ? "success" : "info")
      afterSend()
    },
    onError: (e) => toast(e instanceof Error ? e.message : "Send failed", "error"),
  })
  const run = useMutation({
    mutationFn: () =>
      channelsApi.sequence(
        projectId,
        channel.id,
        steps.map((s) => ({ event: s.event, data: JSON.parse(s.data), delay_ms: s.delay_ms })),
      ),
    onSuccess: () => {
      toast("Sequence started")
      setTimeout(afterSend, 500)
    },
    onError: (e) => toast(e instanceof Error ? e.message : "Could not run sequence", "error"),
  })
  const remove = useMutation({
    mutationFn: () => channelsApi.remove(projectId, channel.id),
    onSuccess: () => {
      toast("Channel deleted")
      onDeleted()
    },
  })

  const stepError = steps.some((s) => !s.event.trim() || validJson(s.data))
  const origin = window.location.origin
  const sseUrl = `${origin}/sse/${projectId}/${channel.path}`
  const wsUrl = `${origin.replace(/^http/, "ws")}/ws/${projectId}/${channel.path}`
  const canSend = !jsonError && !!event.trim() && !send.isPending && channel.enabled
  const total = steps.reduce((a, s) => a + (s.delay_ms || 0), 0)

  const loadSeq = (q: SequenceTemplate) =>
    setSteps(q.steps.map((s) => ({ event: s.event, data: pretty(s.data), delay_ms: s.delay_ms })))
  const patchStep = (i: number, p: Partial<SeqStep>) => setSteps(steps.map((s, j) => (j === i ? { ...s, ...p } : s)))
  const onSendKey = (e: React.KeyboardEvent) => {
    if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && canSend) {
      e.preventDefault()
      send.mutate()
    }
  }

  return (
    <div className="min-w-0 space-y-4">
      <header className="flex flex-wrap items-center gap-3 rounded-xl border border-primary/30 bg-gradient-to-br from-accent-soft to-card p-4">
        <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-primary text-primary-foreground">
          <Radio size={22} />
        </span>
        <div className="min-w-0 flex-1 basis-40">
          <h2 className="truncate text-lg font-semibold tracking-tight">{channel.name}</h2>
          <p className="truncate font-mono text-xs text-muted-foreground">/{channel.path}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Pill label="SSE" n={channel.clients.sse} />
          <Pill label="WS" n={channel.clients.websocket} />
        </div>
        <div className="flex items-center gap-1">
          <Button variant="ghost" size="icon" aria-label="Edit channel" onClick={onEdit}>
            <Pencil size={16} />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            aria-label="Delete channel"
            className="hover:text-destructive"
            onClick={async () => {
              if (
                await confirm({
                  title: `Delete “${channel.name}”?`,
                  message: "Connected clients are disconnected and the event history is lost.",
                  confirmLabel: "Delete channel",
                  danger: true,
                })
              )
                remove.mutate()
            }}
          >
            <Trash2 size={16} />
          </Button>
        </div>
      </header>

      <div className="grid items-start gap-4 xl:grid-cols-[minmax(0,1fr)_22rem]">
        <div className="min-w-0 space-y-4">
          {/* Composer */}
          <section className="rounded-xl border bg-card">
            <div className="flex items-center gap-2 border-b px-4 py-3">
              <Zap size={16} className="text-accent-text" />
              <h3 className="text-sm font-semibold">Send event</h3>
              <span className="ml-auto hidden items-center gap-1 text-xs text-muted-foreground sm:flex">
                <Kbd>⌘</Kbd>
                <Kbd>↵</Kbd> to send
              </span>
            </div>
            <div className="space-y-4 p-4" onKeyDown={onSendKey}>
              <div>
                <Label>Payment presets</Label>
                <div className="flex flex-wrap gap-2">
                  {templates.isLoading && <Skeleton className="h-9 w-64" />}
                  {tpls.map((t) => (
                    <button
                      key={t.name}
                      type="button"
                      onClick={() => {
                        setEvent(t.name)
                        setData(pretty(t.data))
                      }}
                      className={cn(
                        "inline-flex h-9 items-center rounded-full border px-3.5 text-[13px] font-medium transition-colors",
                        event === t.name
                          ? "border-primary bg-accent-soft text-accent-text"
                          : "border-border-strong hover:border-primary/60 hover:bg-muted",
                      )}
                    >
                      {t.label}
                    </button>
                  ))}
                </div>
              </div>
              <div>
                <Label>Event name</Label>
                <Input className="font-mono" value={event} onChange={(e) => setEvent(e.target.value)} />
              </div>
              <div>
                <div className="mb-1.5 flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
                  <label className="text-[13px] font-medium text-secondary-foreground">Data (JSON)</label>
                  <span className={cn("inline-flex items-center gap-1 text-xs", jsonError ? "text-destructive" : "text-success")}>
                    {jsonError ? <XCircle size={13} /> : <CheckCircle2 size={13} />}
                    {jsonError ? "Invalid JSON" : "Valid JSON"}
                  </span>
                </div>
                <p className="mb-1.5 text-xs text-muted-foreground">
                  {"{{uuid}}"}, {"{{now}}"} and {"{{timestamp}}"} are filled in when sent.
                </p>
                <Textarea
                  rows={10}
                  spellCheck={false}
                  aria-invalid={!!jsonError}
                  aria-label="Event data"
                  value={data}
                  onChange={(e) => setData(e.target.value)}
                />
                {jsonError && <p className="mt-1.5 font-mono text-xs break-words text-destructive">{jsonError}</p>}
              </div>
              <div className="flex flex-wrap items-center gap-3">
                <Button size="lg" className="min-w-44" disabled={!canSend} onClick={() => send.mutate()}>
                  <Send size={18} /> {send.isPending ? "Sending…" : "Send to clients"}
                </Button>
                {lastDelivered !== null && (
                  <span
                    className={cn(
                      "inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-sm font-medium",
                      lastDelivered ? "bg-success/12 text-success" : "bg-warning/12 text-warning",
                    )}
                  >
                    {lastDelivered ? <CheckCircle2 size={15} /> : <XCircle size={15} />}
                    delivered to {lastDelivered} client{lastDelivered === 1 ? "" : "s"}
                  </span>
                )}
                {!channel.enabled && <span className="text-sm text-warning">Channel is disabled — enable it to send.</span>}
              </div>
              <ErrorText error={send.error} />
            </div>
          </section>

          {/* Sequence timeline */}
          <section className="rounded-xl border bg-card">
            <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3">
              <ChevronsRight size={16} className="text-accent-text" />
              <h3 className="mr-auto text-sm font-semibold">Sequence</h3>
              {seqTpls.map((q) => (
                <Button key={q.name} size="sm" variant="outline" onClick={() => loadSeq(q)}>
                  {q.label}
                </Button>
              ))}
            </div>
            <div className="p-4">
              {steps.length === 0 && (
                <p className="rounded-lg border border-dashed border-border-strong px-4 py-6 text-center text-sm text-muted-foreground">
                  Chain events with delays — for example <span className="font-mono text-secondary-foreground">pending → 3s → success</span>. Load a
                  preset above or add a step.
                </p>
              )}
              <ol className="relative">
                {steps.map((s, i) => (
                  <li key={i} className="relative flex gap-3 pb-4 last:pb-0">
                    {i < steps.length - 1 && <span className="absolute top-8 bottom-0 left-[13px] w-px bg-border-strong" aria-hidden />}
                    <span className="z-10 mt-1 flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-primary font-mono text-xs text-primary-foreground">
                      {i + 1}
                    </span>
                    <div className="min-w-0 flex-1 space-y-2 rounded-lg border bg-background p-3">
                      <div className="flex flex-wrap items-center gap-2">
                        <Input
                          aria-label="Event"
                          className="min-w-40 flex-1 font-mono"
                          placeholder="event name"
                          value={s.event}
                          onChange={(e) => patchStep(i, { event: e.target.value })}
                        />
                        <div className="flex items-center gap-1.5">
                          <span className="text-xs text-muted-foreground">after</span>
                          <Input
                            aria-label="Delay in ms"
                            className="w-24"
                            type="number"
                            min={0}
                            value={s.delay_ms}
                            onChange={(e) => patchStep(i, { delay_ms: Number(e.target.value) })}
                          />
                          <span className="text-xs text-muted-foreground">ms</span>
                        </div>
                        <Button variant="ghost" size="icon" aria-label="Remove step" onClick={() => setSteps(steps.filter((_, j) => j !== i))}>
                          <X size={16} />
                        </Button>
                      </div>
                      <Textarea
                        rows={4}
                        spellCheck={false}
                        aria-label="Step data"
                        aria-invalid={!!validJson(s.data)}
                        value={s.data}
                        onChange={(e) => patchStep(i, { data: e.target.value })}
                      />
                      {validJson(s.data) && <p className="text-xs text-destructive">Invalid JSON</p>}
                    </div>
                  </li>
                ))}
              </ol>
              <div className="mt-4 flex flex-wrap items-center gap-2">
                <Button variant="outline" onClick={() => setSteps([...steps, { event: "", data: "{}", delay_ms: 1000 }])}>
                  <Plus size={16} /> Add step
                </Button>
                <Button disabled={!steps.length || stepError || run.isPending || !channel.enabled} onClick={() => run.mutate()}>
                  <Play size={16} /> Run sequence
                </Button>
                {steps.length > 0 && (
                  <span className="text-xs text-muted-foreground">
                    {steps.length} step{steps.length === 1 ? "" : "s"} · {(total / 1000).toFixed(total % 1000 ? 1 : 0)}s total
                  </span>
                )}
              </div>
              <div className="mt-2">
                <ErrorText error={run.error} />
              </div>
            </div>
          </section>
        </div>

        <div className="min-w-0 space-y-4">
          {/* Event feed (terminal) */}
          <section className="overflow-hidden rounded-xl border border-[#1e2230] bg-[#0b0d12] text-[#c9ccd6]">
            <div className="flex items-center gap-2 border-b border-[#1e2230] px-4 py-2.5">
              <LiveDot on />
              <h3 className="font-mono text-xs tracking-wide text-[#e4e6ec] uppercase">Event feed</h3>
              <span className="ml-auto font-mono text-[11px] text-[#8b90a0]">{events.data?.length ?? 0}</span>
            </div>
            <ul className="max-h-[26rem] min-h-40 overflow-y-auto font-mono text-xs">
              {events.isLoading && <li className="p-4 text-[#8b90a0]">Loading…</li>}
              {events.data?.map((e) => (
                <li key={e.id} className="border-b border-[#1e2230] px-4 py-2.5 last:border-0">
                  <div className="flex items-center gap-2">
                    <time className="text-[#8b90a0]">{new Date(e.ts).toLocaleTimeString([], { hour12: false })}</time>
                    <span className="min-w-0 flex-1 truncate font-semibold text-[#a5a3fa]">{e.event}</span>
                    <span className={cn("shrink-0", e.delivered ? "text-[#34d399]" : "text-[#fbbf24]")}>→ {e.delivered}</span>
                  </div>
                  <div className="mt-1 truncate text-[#8b90a0]">{JSON.stringify(e.data)}</div>
                </li>
              ))}
              {events.data?.length === 0 && <li className="p-4 text-[#8b90a0]">$ waiting for the first event…</li>}
            </ul>
          </section>

          {/* Connect snippets */}
          <section className="rounded-xl border bg-card">
            <div className="border-b px-4 py-3">
              <h3 className="text-sm font-semibold">Connect from your frontend</h3>
            </div>
            <div className="space-y-3 p-4">
              <div role="tablist" className="inline-flex rounded-lg bg-muted p-1">
                {(
                  [
                    ["sse", "EventSource"],
                    ["ws", "WebSocket"],
                  ] as const
                ).map(([k, l]) => (
                  <button
                    key={k}
                    role="tab"
                    aria-selected={snippet === k}
                    onClick={() => setSnippet(k)}
                    className={cn(
                      "h-9 rounded-md px-3 text-[13px] font-medium",
                      snippet === k ? "bg-card text-foreground shadow-sm" : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {l}
                  </button>
                ))}
              </div>
              {snippet === "sse" ? (
                <CopyBlock
                  label="SSE"
                  text={`const es = new EventSource("${sseUrl}")\nes.addEventListener("payment.success", (e) => {\n  console.log(JSON.parse(e.data))\n})`}
                />
              ) : (
                <CopyBlock
                  label="WebSocket"
                  text={`const ws = new WebSocket("${wsUrl}")\nws.onmessage = (m) => {\n  const { event, data } = JSON.parse(m.data)\n  console.log(event, data)\n}`}
                />
              )}
            </div>
          </section>
        </div>
      </div>
    </div>
  )
}
