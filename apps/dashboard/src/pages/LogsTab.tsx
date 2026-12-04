import { useEffect, useMemo, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Pause, Play, ScrollText, Search } from "lucide-react"
import { logsApi, streamLogs, type RequestLog } from "@/lib/api"
import { cn } from "@/lib/utils"
import {
  Button,
  Card,
  CopyButton,
  Drawer,
  EmptyState,
  Input,
  LiveDot,
  MethodBadge,
  Skeleton,
  StatusBadge,
} from "@/components/ui"

const MAX_ROWS = 500

export function LogsTab({ projectId }: { projectId: string }) {
  const initial = useQuery({ queryKey: ["logs", projectId], queryFn: () => logsApi.list(projectId), gcTime: 0 })
  const [live, setLive] = useState<RequestLog[]>([])
  const [connected, setConnected] = useState(false)
  const [paused, setPaused] = useState<RequestLog[] | null>(null)
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [search, setSearch] = useState("")

  useEffect(() => {
    setLive([])
    return streamLogs(projectId, (l) => setLive((prev) => [l, ...prev].slice(0, MAX_ROWS)), setConnected)
  }, [projectId])

  // Live rows first; the initial fetch may overlap with them, so dedupe by id.
  const all = useMemo(() => {
    const seen = new Set<string>()
    return [...live, ...(initial.data ?? [])].filter((l) => !seen.has(l.id) && seen.add(l.id))
  }, [live, initial.data])
  const base = paused ?? all
  const q = search.trim().toLowerCase()
  const rows = q ? base.filter((l) => `${l.method} ${l.path} ${l.query} ${l.status}`.toLowerCase().includes(q)) : base
  const selected = all.find((l) => l.id === selectedId) ?? null
  const behind = paused ? all.length - paused.length : 0

  return (
    <div>
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <span
          className={cn(
            "inline-flex h-10 items-center gap-2 rounded-lg border px-3 text-sm",
            paused ? "text-warning" : connected ? "text-success" : "text-muted-foreground",
          )}
        >
          <LiveDot on={connected && !paused} />
          {paused ? "Paused" : connected ? "Live" : "Reconnecting…"}
        </span>
        <div className="relative min-w-48 flex-1">
          <Search size={16} className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted-foreground" />
          <Input
            aria-label="Filter requests"
            className="pl-9"
            placeholder="Filter by method, path or status…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>
        <Button variant="outline" onClick={() => setPaused(paused ? null : all)}>
          {paused ? <Play size={16} /> : <Pause size={16} />}
          {paused ? (behind ? `Resume (${behind} new)` : "Resume") : "Pause"}
        </Button>
      </div>

      {initial.isLoading && (
        <div className="space-y-2">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-11" />
          ))}
        </div>
      )}

      {!initial.isLoading && base.length === 0 && (
        <Card>
          <EmptyState icon={<ScrollText size={30} className="text-muted-foreground" />} title="No requests yet">
            Call <code className="font-mono text-secondary-foreground">/mock/{projectId}/…</code> from your app or curl. Requests show up here in real time and are kept for 24 hours.
          </EmptyState>
        </Card>
      )}

      {base.length > 0 && (
        <Card className="overflow-hidden">
          <div role="table" aria-label="Request log" className="text-sm">
            <div
              role="row"
              className="hidden grid-cols-[6rem_5rem_1fr_4.5rem_5rem] gap-3 border-b bg-muted/50 px-4 py-2 text-[11px] font-medium tracking-wide text-muted-foreground uppercase sm:grid"
            >
              <span role="columnheader">Time</span>
              <span role="columnheader">Method</span>
              <span role="columnheader">Path</span>
              <span role="columnheader">Status</span>
              <span role="columnheader" className="text-right">
                Took
              </span>
            </div>
            <ul className="divide-y">
              {rows.map((l) => (
                <li key={l.id} role="row">
                  <button
                    onClick={() => setSelectedId(l.id)}
                    className={cn(
                      "grid min-h-12 w-full grid-cols-[auto_1fr_auto] items-center gap-x-3 gap-y-1 px-4 py-2 text-left transition-colors hover:bg-muted/60 sm:grid-cols-[6rem_5rem_1fr_4.5rem_5rem]",
                      selectedId === l.id && "bg-accent-soft",
                    )}
                  >
                    <time className="order-3 col-span-3 font-mono text-[11px] text-muted-foreground sm:order-none sm:col-span-1">
                      {new Date(l.logged_at).toLocaleTimeString([], { hour12: false })}
                    </time>
                    <MethodBadge method={l.method} />
                    <span className="min-w-0 truncate font-mono text-[13px]">
                      {l.path}
                      {l.query && <span className="text-muted-foreground">?{l.query}</span>}
                      {!l.rule_matched && (
                        <span className="ml-2 rounded bg-warning/12 px-1 py-0.5 align-middle text-[10px] text-warning">no rule</span>
                      )}
                    </span>
                    <StatusBadge status={l.status} className="justify-self-start" />
                    <span className="hidden text-right font-mono text-xs text-muted-foreground sm:block">{l.duration_ms}ms</span>
                  </button>
                </li>
              ))}
              {rows.length === 0 && <li className="p-8 text-center text-sm text-muted-foreground">No requests match your filter.</li>}
            </ul>
          </div>
        </Card>
      )}

      {selected && (
        <Drawer
          title={
            <span className="flex items-center gap-2.5">
              <MethodBadge method={selected.method} />
              <StatusBadge status={selected.status} />
            </span>
          }
          subtitle={`${new Date(selected.logged_at).toLocaleString()} · ${selected.duration_ms}ms · ${selected.rule_matched ? "rule matched" : "no rule matched"}`}
          onClose={() => setSelectedId(null)}
          width="max-w-3xl"
        >
          <LogDetail log={selected} />
        </Drawer>
      )}
    </div>
  )
}

function LogDetail({ log }: { log: RequestLog }) {
  const url = log.path + (log.query ? `?${log.query}` : "")
  return (
    <div className="space-y-5 p-5">
      <div className="flex items-center rounded-lg border bg-card pl-3">
        <code className="min-w-0 flex-1 truncate font-mono text-sm">{url}</code>
        <CopyButton text={url} />
      </div>
      <Block title="Request headers" value={headersText(log.request_headers)} />
      <Block title="Request body" value={pretty(log.request_body)} />
      <Block title="Response headers" value={headersText(log.response_headers)} />
      <Block title="Response body" value={pretty(log.response_body)} />
    </div>
  )
}

function headersText(h: Record<string, string> | null) {
  return Object.entries(h ?? {})
    .map(([k, v]) => `${k}: ${v}`)
    .join("\n")
}

function pretty(s: string) {
  try {
    return JSON.stringify(JSON.parse(s), null, 2)
  } catch {
    return s
  }
}

function Block({ title, value }: { title: string; value: string }) {
  return (
    <div className="overflow-hidden rounded-lg border bg-card">
      <div className="flex items-center justify-between border-b bg-muted/50 px-3 py-1">
        <h3 className="text-xs font-medium text-muted-foreground">{title}</h3>
        {value && <CopyButton text={value} />}
      </div>
      <pre className="max-h-80 overflow-auto p-3 text-xs leading-relaxed break-all whitespace-pre-wrap">
        {value || <span className="text-muted-foreground">(empty)</span>}
      </pre>
    </div>
  )
}
