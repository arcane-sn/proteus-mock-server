import { useEffect, useRef, useState } from "react"
import { Link, useParams, useSearchParams } from "react-router-dom"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Check, ChevronDown, FileUp, ListChecks, Radio, RotateCcw, ScrollText, Settings2, Users } from "lucide-react"
import { channelsApi, membersApi, projectOpsApi, projectsApi, rulesApi } from "@/lib/api"
import { cn } from "@/lib/utils"
import { Button, CopyButton, Dialog, ErrorText, Input, Label, Section, Skeleton } from "@/components/ui"
import { useConfirm, useToast } from "@/components/feedback"
import { RulesTab } from "@/pages/RulesTab"
import { LogsTab } from "@/pages/LogsTab"
import { RealtimeTab } from "@/pages/RealtimeTab"

const TABS = [
  { id: "rules", label: "Rules", icon: ListChecks },
  { id: "realtime", label: "Realtime", icon: Radio },
  { id: "logs", label: "Logs", icon: ScrollText },
  { id: "settings", label: "Settings", icon: Settings2 },
] as const
type Tab = (typeof TABS)[number]["id"]

export function ProjectPage() {
  const { id = "" } = useParams()
  const [params, setParams] = useSearchParams()
  const tab = (TABS.find((t) => t.id === params.get("tab"))?.id ?? "rules") as Tab
  const setTab = (t: Tab) => setParams(t === "rules" ? {} : { tab: t }, { replace: true })

  const projects = useQuery({ queryKey: ["projects"], queryFn: projectsApi.list })
  const project = projects.data?.find((p) => p.id === id)
  const rules = useQuery({ queryKey: ["rules", id], queryFn: () => rulesApi.list(id), enabled: !!project })
  const channels = useQuery({ queryKey: ["channels", id], queryFn: () => channelsApi.list(id), enabled: !!project })
  const counts: Partial<Record<Tab, number | undefined>> = { rules: rules.data?.length, realtime: channels.data?.length }

  if (projects.isLoading) {
    return (
      <div className="mx-auto max-w-5xl space-y-4 px-4 py-8 sm:px-7">
        <Skeleton className="h-8 w-56" />
        <Skeleton className="h-10 w-full" />
        <Skeleton className="h-64 w-full" />
      </div>
    )
  }
  if (!project) {
    return (
      <div className="mx-auto max-w-md px-4 py-20 text-center">
        <h1 className="text-xl font-semibold">Project not found</h1>
        <p className="mt-1 text-sm text-muted-foreground">It may have been deleted, or you no longer have access.</p>
        <Link to="/" className="mt-4 inline-block font-medium text-accent-text hover:underline">
          Back to projects
        </Link>
      </div>
    )
  }
  const mockUrl = `${window.location.origin}/mock/${id}`

  return (
    <div className="flex min-h-full flex-col">
      <div className="sticky top-0 z-30 border-b bg-background/95 backdrop-blur">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-4 gap-y-2 px-4 pt-4 sm:px-7">
          <nav aria-label="Breadcrumb" className="flex min-w-0 items-center gap-1.5 text-sm">
            <Link to="/" className="rounded-md px-1 py-1 text-muted-foreground hover:text-foreground">
              Projects
            </Link>
            <span className="text-muted-foreground/60">/</span>
            <ProjectSwitcher currentId={id} currentName={project.name} />
          </nav>
          <div className="ml-auto flex min-w-0 items-center rounded-lg border bg-card pl-3">
            <code className="truncate font-mono text-xs text-muted-foreground" title="Mock base URL">
              {mockUrl}
            </code>
            <CopyButton text={mockUrl} className="ml-1 h-9" />
          </div>
        </div>
        <div className="mx-auto max-w-7xl overflow-x-auto px-4 sm:px-7">
          <div role="tablist" aria-label="Project sections" className="flex min-w-max gap-1">
            {TABS.map(({ id: t, label, icon: Icon }) => {
              const active = tab === t
              return (
                <button
                  key={t}
                  role="tab"
                  aria-selected={active}
                  onClick={() => setTab(t)}
                  className={cn(
                    "-mb-px flex h-12 items-center gap-2 border-b-2 px-3 text-sm font-medium transition-colors",
                    active
                      ? "border-primary text-foreground"
                      : "border-transparent text-muted-foreground hover:text-foreground",
                  )}
                >
                  <Icon size={16} className={active ? "text-accent-text" : ""} />
                  {label}
                  {counts[t] !== undefined && (
                    <span
                      className={cn(
                        "rounded-full px-1.5 py-0.5 font-mono text-[10px] leading-none",
                        active ? "bg-accent-soft text-accent-text" : "bg-muted text-muted-foreground",
                      )}
                    >
                      {counts[t]}
                    </span>
                  )}
                </button>
              )
            })}
          </div>
        </div>
      </div>
      <div className="mx-auto w-full max-w-7xl flex-1 px-4 py-6 sm:px-7">
        {tab === "rules" && <RulesTab projectId={id} />}
        {tab === "realtime" && <RealtimeTab projectId={id} />}
        {tab === "logs" && <LogsTab projectId={id} />}
        {tab === "settings" && (
          <SettingsTab projectId={id} name={project.name} proxyUrl={project.proxy_url ?? ""} />
        )}
      </div>
    </div>
  )
}

function ProjectSwitcher({ currentId, currentName }: { currentId: string; currentName: string }) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  const projects = useQuery({ queryKey: ["projects"], queryFn: projectsApi.list })
  useEffect(() => {
    if (!open) return
    const close = (e: Event) => {
      if (e instanceof KeyboardEvent ? e.key === "Escape" : !ref.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener("mousedown", close)
    document.addEventListener("keydown", close)
    return () => {
      document.removeEventListener("mousedown", close)
      document.removeEventListener("keydown", close)
    }
  }, [open])
  return (
    <div ref={ref} className="relative min-w-0">
      <button
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex h-10 max-w-[60vw] items-center gap-1.5 rounded-lg px-2 font-semibold hover:bg-muted"
      >
        <span className="truncate">{currentName}</span>
        <ChevronDown size={15} className="shrink-0 text-muted-foreground" />
      </button>
      {open && (
        <ul
          role="listbox"
          className="anim-rise absolute top-full left-0 z-40 mt-1 max-h-72 w-64 overflow-y-auto rounded-xl border border-border-strong bg-card p-1 shadow-xl"
        >
          {projects.data?.map((p) => (
            <li key={p.id} role="option" aria-selected={p.id === currentId}>
              <Link
                to={`/projects/${p.id}`}
                onClick={() => setOpen(false)}
                className="flex h-10 items-center gap-2 rounded-lg px-3 text-sm hover:bg-muted"
              >
                <span className="flex-1 truncate">{p.name}</span>
                {p.id === currentId && <Check size={15} className="text-accent-text" />}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function SettingsTab({ projectId, name, proxyUrl }: { projectId: string; name: string; proxyUrl: string }) {
  const qc = useQueryClient()
  const toast = useToast()
  const confirm = useConfirm()
  const [value, setValue] = useState(name)
  const [proxy, setProxy] = useState(proxyUrl)
  const [dialog, setDialog] = useState<"import" | "members" | null>(null)
  const save = useMutation({
    mutationFn: () => projectsApi.update(projectId, value.trim(), proxy.trim()),
    onSuccess: () => {
      toast("Settings saved")
      qc.invalidateQueries({ queryKey: ["projects"] })
    },
  })
  const reset = useMutation({
    mutationFn: () => projectOpsApi.resetState(projectId),
    onSuccess: () => toast("State and counters reset"),
    onError: (e) => toast(e instanceof Error ? e.message : "Reset failed", "error"),
  })
  const dirty = value.trim() !== name || proxy.trim() !== proxyUrl

  return (
    <div className="mx-auto max-w-2xl space-y-5">
      <Section title="General">
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault()
            if (dirty && value.trim()) save.mutate()
          }}
        >
          <div>
            <Label>Project name</Label>
            <Input value={value} onChange={(e) => setValue(e.target.value)} />
          </div>
          <div>
            <Label hint="Requests that match no rule are forwarded here. Leave empty to answer 404.">Proxy URL</Label>
            <Input
              className="font-mono"
              placeholder="https://api.example.com"
              value={proxy}
              onChange={(e) => setProxy(e.target.value)}
            />
          </div>
          <ErrorText error={save.error} />
          <Button type="submit" disabled={!value.trim() || !dirty || save.isPending}>
            Save changes
          </Button>
        </form>
      </Section>

      <Section title="Tools" description="Bring in an existing API, share the project, or start from a clean slate.">
        <div className="grid gap-3 sm:grid-cols-3">
          <ToolCard icon={FileUp} title="Import spec" text="OpenAPI or Postman" onClick={() => setDialog("import")} />
          <ToolCard icon={Users} title="Members" text="Share this project" onClick={() => setDialog("members")} />
          <ToolCard
            icon={RotateCcw}
            title="Reset state"
            text="Clear saved state and counters"
            disabled={reset.isPending}
            onClick={async () => {
              if (
                await confirm({
                  title: "Reset state?",
                  message: "Saved {{state.*}} values and rule call counters ({{seq}}) go back to empty.",
                  confirmLabel: "Reset",
                  danger: true,
                })
              )
                reset.mutate()
            }}
          />
        </div>
      </Section>

      <p className="px-1 text-xs text-muted-foreground">
        Call your mocks at <code className="font-mono text-secondary-foreground">/mock/{projectId}/&lt;path&gt;</code>. Request logs are kept for
        24 hours.
      </p>
      {dialog === "import" && <ImportDialog projectId={projectId} onClose={() => setDialog(null)} />}
      {dialog === "members" && <MembersDialog projectId={projectId} onClose={() => setDialog(null)} />}
    </div>
  )
}

function ToolCard({
  icon: Icon,
  title,
  text,
  onClick,
  disabled,
}: {
  icon: typeof Users
  title: string
  text: string
  onClick: () => void
  disabled?: boolean
}) {
  return (
    <button
      type="button"
      disabled={disabled}
      onClick={onClick}
      className="flex flex-col items-start gap-2 rounded-xl border border-border-strong bg-background p-4 text-left transition-colors hover:border-primary/60 hover:bg-muted disabled:opacity-50"
    >
      <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-accent-soft text-accent-text">
        <Icon size={18} />
      </span>
      <span className="text-sm font-semibold">{title}</span>
      <span className="text-xs text-muted-foreground">{text}</span>
    </button>
  )
}

function ImportDialog({ projectId, onClose }: { projectId: string; onClose: () => void }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [spec, setSpec] = useState("")
  const [fileName, setFileName] = useState("")
  const run = useMutation({
    mutationFn: () => projectOpsApi.importSpec(projectId, spec),
    onSuccess: (r) => {
      toast(`Imported ${r.created} rule${r.created === 1 ? "" : "s"}${r.skipped ? `, skipped ${r.skipped}` : ""}`)
      qc.invalidateQueries({ queryKey: ["rules", projectId] })
    },
  })
  return (
    <Dialog title="Import OpenAPI / Postman" onClose={onClose} wide>
      <div className="space-y-4">
        <label className="flex cursor-pointer flex-col items-center gap-1 rounded-xl border-2 border-dashed border-border-strong bg-background px-4 py-6 text-center text-sm hover:border-primary/60">
          <FileUp size={22} className="text-accent-text" />
          <span className="font-medium">{fileName || "Choose a .json, .yaml or .yml file"}</span>
          <span className="text-xs text-muted-foreground">or paste the content below</span>
          <input
            type="file"
            accept=".json,.yaml,.yml"
            className="sr-only"
            onChange={async (e) => {
              const f = e.target.files?.[0]
              if (f) {
                setFileName(f.name)
                setSpec(await f.text())
              }
            }}
          />
        </label>
        <textarea
          className="h-48 w-full rounded-lg border border-border-strong bg-card p-3 font-mono text-xs"
          placeholder="Paste an OpenAPI 3 (JSON/YAML) or Postman collection here"
          aria-label="Spec content"
          value={spec}
          onChange={(e) => setSpec(e.target.value)}
        />
        <ErrorText error={run.error} />
        {run.data && (
          <p className="rounded-lg bg-success/10 px-3 py-2 text-sm text-success">
            Created <b>{run.data.created}</b> rules, skipped <b>{run.data.skipped}</b> (already existing or not mockable).
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={onClose}>
            Close
          </Button>
          <Button disabled={!spec.trim() || run.isPending} onClick={() => run.mutate()}>
            {run.isPending ? "Importing…" : "Import"}
          </Button>
        </div>
      </div>
    </Dialog>
  )
}

function MembersDialog({ projectId, onClose }: { projectId: string; onClose: () => void }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [email, setEmail] = useState("")
  const members = useQuery({ queryKey: ["members", projectId], queryFn: () => membersApi.list(projectId) })
  const refresh = () => qc.invalidateQueries({ queryKey: ["members", projectId] })
  const add = useMutation({
    mutationFn: () => membersApi.add(projectId, email.trim()),
    onSuccess: () => {
      toast("Member added")
      setEmail("")
      refresh()
    },
  })
  const remove = useMutation({
    mutationFn: (uid: string) => membersApi.remove(projectId, uid),
    onSuccess: () => {
      toast("Member removed")
      refresh()
    },
  })
  return (
    <Dialog title="Members" onClose={onClose}>
      <div className="space-y-4">
        <ul className="divide-y rounded-lg border">
          {members.isLoading && <li className="p-3"><Skeleton className="h-5 w-full" /></li>}
          {members.data?.map((m) => (
            <li key={m.user_id} className="flex items-center gap-2 py-1 pr-1 pl-3 text-sm">
              <span className="flex-1 truncate">{m.email}</span>
              {m.role && <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">{m.role}</span>}
              {m.role !== "owner" && (
                <Button variant="ghost" size="sm" onClick={() => remove.mutate(m.user_id)}>
                  Remove
                </Button>
              )}
            </li>
          ))}
        </ul>
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            if (email.trim()) add.mutate()
          }}
        >
          <Input
            type="email"
            aria-label="Teammate email"
            placeholder="teammate@example.com"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
          <Button type="submit" disabled={add.isPending}>
            Add
          </Button>
        </form>
        <ErrorText error={members.error ?? add.error ?? remove.error} />
        <p className="text-xs text-muted-foreground">Only the owner can add or remove members. Members can edit rules and channels.</p>
      </div>
    </Dialog>
  )
}
