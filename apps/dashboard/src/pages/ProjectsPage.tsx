import { useState, type FormEvent } from "react"
import { Link } from "react-router-dom"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowRight, FolderPlus, Plus, Trash2 } from "lucide-react"
import { projectsApi } from "@/lib/api"
import { Button, Card, Dialog, EmptyState, ErrorText, Input, Label, Skeleton } from "@/components/ui"
import { useConfirm, useToast } from "@/components/feedback"

export function ProjectsPage() {
  const qc = useQueryClient()
  const toast = useToast()
  const confirm = useConfirm()
  const [name, setName] = useState("")
  const [creating, setCreating] = useState(false)
  const projects = useQuery({ queryKey: ["projects"], queryFn: projectsApi.list })
  const create = useMutation({
    mutationFn: projectsApi.create,
    onSuccess: (p) => {
      setName("")
      setCreating(false)
      toast(`Project “${p.name}” created`)
      qc.invalidateQueries({ queryKey: ["projects"] })
    },
  })
  const remove = useMutation({
    mutationFn: projectsApi.remove,
    onSuccess: () => {
      toast("Project deleted")
      qc.invalidateQueries({ queryKey: ["projects"] })
    },
    onError: (e) => toast(e instanceof Error ? e.message : "Could not delete project", "error"),
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    if (name.trim()) create.mutate(name.trim())
  }

  const list = projects.data ?? []
  return (
    <div className="mx-auto max-w-5xl px-4 py-8 sm:px-7">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Projects</h1>
          <p className="mt-1 text-sm text-muted-foreground">Each project has its own mock URL, rules and realtime channels.</p>
        </div>
        {list.length > 0 && (
          <Button onClick={() => setCreating(true)}>
            <Plus size={16} /> New project
          </Button>
        )}
      </div>

      <div className="mt-6">
        <ErrorText error={projects.error} />
        {projects.isLoading && (
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-28" />
            ))}
          </div>
        )}
        {projects.data && list.length === 0 && (
          <Card>
            <EmptyState
              title="Create your first project"
              action={
                <Button size="lg" onClick={() => setCreating(true)}>
                  <FolderPlus size={18} /> New project
                </Button>
              }
            >
              A project groups the mocks of one app: HTTP rules, plus SSE and WebSocket channels for realtime events.
            </EmptyState>
          </Card>
        )}
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {list.map((p) => (
            <Card key={p.id} className="group relative transition-colors hover:border-primary/60">
              <Link to={`/projects/${p.id}`} className="block rounded-xl p-5 pr-14">
                <div className="flex items-center gap-2">
                  <h2 className="truncate text-base font-semibold tracking-tight">{p.name}</h2>
                  {p.role === "member" && (
                    <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">shared</span>
                  )}
                </div>
                <p className="mt-2 truncate font-mono text-xs text-muted-foreground">/mock/{p.id}</p>
                <span className="mt-4 inline-flex items-center gap-1 text-sm font-medium text-accent-text">
                  Open <ArrowRight size={14} className="transition-transform group-hover:translate-x-0.5" />
                </span>
              </Link>
              {p.role !== "member" && (
                <Button
                  variant="ghost"
                  size="icon"
                  className="absolute top-3 right-3 text-muted-foreground opacity-100 hover:text-destructive sm:opacity-0 sm:group-focus-within:opacity-100 sm:group-hover:opacity-100"
                  aria-label={`Delete ${p.name}`}
                  onClick={async () => {
                    if (
                      await confirm({
                        title: `Delete “${p.name}”?`,
                        message: "Its rules and channels stop working. This cannot be undone.",
                        confirmLabel: "Delete project",
                        danger: true,
                      })
                    )
                      remove.mutate(p.id)
                  }}
                >
                  <Trash2 size={16} />
                </Button>
              )}
            </Card>
          ))}
        </div>
      </div>

      {creating && (
        <Dialog title="New project" onClose={() => setCreating(false)}>
          <form onSubmit={submit} className="space-y-4">
            <div>
              <Label>Project name</Label>
              <Input autoFocus placeholder="e.g. Checkout app" value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <ErrorText error={create.error} />
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setCreating(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={!name.trim() || create.isPending}>
                Create project
              </Button>
            </div>
          </form>
        </Dialog>
      )}
    </div>
  )
}
