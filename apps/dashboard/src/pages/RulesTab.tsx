import { useDeferredValue, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Braces, Pencil, Plus, Search, Trash2, X } from "lucide-react";
import {
  DEFAULT_DATASET_CONFIG,
  rulesApi,
  type BodyCond,
  type Cond,
  type DatasetConfig,
  type ResponseMode,
  type Rule,
  type RuleInput,
  type RuleResponse,
} from "@/lib/api";
import { cn, formatJson } from "@/lib/utils";
import {
  Badge,
  Button,
  Card,
  Drawer,
  EmptyState,
  ErrorText,
  FieldError,
  Input,
  Kbd,
  Label,
  MethodBadge,
  Section,
  Select,
  Skeleton,
  StatusBadge,
  Switch,
  Textarea,
} from "@/components/ui";
import { useConfirm, useToast } from "@/components/feedback";
import { DatasetEditor, parseDataset } from "./DatasetEditor";

const METHODS = ["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"];
const FAULTS = [
  ["", "None"],
  ["timeout", "Timeout (hang)"],
  ["connection_reset", "Connection reset"],
  ["empty_response", "Empty response"],
];
const OPS = ["equals", "contains", "exists", "regex"] as const;
const BODY_OPS = ["contains", "json_path_equals", "regex"] as const;
const CHEATS: [string, string][] = [
  ["{{request.params.id}}", "path param"],
  ["{{request.query.q}}", "query string"],
  ["{{request.headers.x-id}}", "request header"],
  ["{{request.body.user.id}}", "JSON body field"],
  ["{{uuid}} {{now}} {{timestamp}}", "generated"],
  ["{{seq}}", "per-rule call counter"],
  ["{{state.key}}", "value saved by a rule's State set"],
  [
    "{{random.int.1.100}} {{random.bool}} {{random.pick.a|b|c}}",
    "random values",
  ],
  [
    "{{faker.name}} {{faker.email}} {{faker.phone}} {{faker.company}}",
    "fake data",
  ],
];
const CHIPS = [
  "request.params.id",
  "request.query.q",
  "request.body.field",
  "uuid",
  "now",
  "seq",
  "state.key",
  "random.int.1.100",
  "faker.name",
  "faker.email",
];

const blank: RuleInput = {
  method: "GET",
  path: "/",
  response_status: 200,
  response_headers: { "Content-Type": "application/json" },
  response_body: '{\n  "ok": true\n}',
  enabled: true,
  priority: 0,
  delay_ms: 0,
  fault: "",
  response_mode: "single",
  responses: [],
  query_conditions: [],
  header_conditions: [],
  body_conditions: [],
  state_set: {},
  dataset_config: DEFAULT_DATASET_CONFIG,
};

export function RulesTab({ projectId }: { projectId: string }) {
  const qc = useQueryClient();
  const toast = useToast();
  const confirm = useConfirm();
  const [editing, setEditing] = useState<Rule | "new" | null>(null);
  const [search, setSearch] = useState("");
  const [method, setMethod] = useState("");
  const rules = useQuery({
    queryKey: ["rules", projectId],
    queryFn: () => rulesApi.list(projectId),
  });
  const refresh = () =>
    qc.invalidateQueries({ queryKey: ["rules", projectId] });

  const toggle = useMutation({
    mutationFn: (r: Rule) => rulesApi.toggle(projectId, r.id, !r.enabled),
    onSuccess: refresh,
    onError: (e) =>
      toast(e instanceof Error ? e.message : "Could not update rule", "error"),
  });
  const remove = useMutation({
    mutationFn: (r: Rule) => rulesApi.remove(projectId, r.id),
    onSuccess: () => {
      toast("Rule deleted");
      refresh();
    },
    onError: (e) =>
      toast(e instanceof Error ? e.message : "Could not delete rule", "error"),
  });
  const askDelete = async (r: Rule) =>
    (await confirm({
      title: "Delete this rule?",
      message: `${r.method} ${r.path} will stop answering immediately.`,
      confirmLabel: "Delete rule",
      danger: true,
    })) && remove.mutateAsync(r);

  const all = rules.data ?? [];
  const shown = useMemo(() => {
    const q = search.trim().toLowerCase();
    return all.filter(
      (r) =>
        (!method || r.method === method) &&
        (!q || r.path.toLowerCase().includes(q)),
    );
  }, [all, search, method]);

  return (
    <div>
      {all.length > 0 && (
        <div className="mb-4 flex flex-wrap items-center gap-2">
          <div className="relative min-w-48 flex-1">
            <Search
              size={16}
              className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              aria-label="Search rules by path"
              className="pl-9"
              placeholder="Search by path…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </div>
          <Select
            className="w-36"
            aria-label="Filter by method"
            value={method}
            onChange={(e) => setMethod(e.target.value)}
          >
            <option value="">All methods</option>
            {METHODS.map((m) => (
              <option key={m}>{m}</option>
            ))}
          </Select>
          <Button onClick={() => setEditing("new")}>
            <Plus size={16} /> New rule
          </Button>
        </div>
      )}

      <ErrorText error={rules.error} />
      {rules.isLoading && (
        <div className="space-y-2">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-16" />
          ))}
        </div>
      )}

      {rules.data && all.length === 0 && (
        <Card>
          <EmptyState
            title="No rules yet"
            action={
              <>
                <Button size="lg" onClick={() => setEditing("new")}>
                  <Plus size={18} /> Create your first rule
                </Button>
              </>
            }
          >
            A rule says: when a request matches a method and path, answer with
            this response. You can also import an OpenAPI or Postman file from
            Settings → Import spec.
          </EmptyState>
        </Card>
      )}

      {all.length > 0 && shown.length === 0 && (
        <Card>
          <EmptyState
            icon={<Search size={28} className="text-muted-foreground" />}
            title="No rules match your filter"
          >
            Try another path or method.
          </EmptyState>
        </Card>
      )}

      <ul className="space-y-2">
        {shown.map((r) => (
          <li key={r.id}>
            <Card
              className={cn(
                "group flex items-center gap-3 pr-2 transition-colors hover:border-primary/50",
                !r.enabled && "bg-card/50",
              )}
            >
              <button
                type="button"
                onClick={() => setEditing(r)}
                className="flex min-h-16 min-w-0 flex-1 items-center gap-3 rounded-xl py-3 pl-4 text-left"
                aria-label={`Edit ${r.method} ${r.path}`}
              >
                <MethodBadge
                  method={r.method}
                  className={!r.enabled ? "opacity-50" : ""}
                />
                <span className="min-w-0 flex-1">
                  <span
                    className={cn(
                      "block truncate font-mono text-sm",
                      !r.enabled && "text-muted-foreground",
                    )}
                  >
                    {r.path}
                  </span>
                  <span className="mt-1.5 flex flex-wrap items-center gap-1.5">
                    <StatusBadge status={r.response_status} />
                    {!!r.priority && (
                      <Badge title="Priority">P{r.priority}</Badge>
                    )}
                    {!!r.delay_ms && (
                      <Badge title="Delay">{r.delay_ms}ms</Badge>
                    )}
                    {!!r.fault && (
                      <Badge className="bg-destructive/12 text-destructive">
                        {r.fault}
                      </Badge>
                    )}
                    {r.response_mode === "dataset" ? (
                      <Badge title="Paginated dataset">
                        dataset · {(r.dataset_size ?? 0).toLocaleString()} rows
                      </Badge>
                    ) : (
                      r.response_mode &&
                      r.response_mode !== "single" && (
                        <Badge>{r.response_mode}</Badge>
                      )
                    )}
                    {!!(
                      r.query_conditions?.length ||
                      r.header_conditions?.length ||
                      r.body_conditions?.length
                    ) && (
                      <Badge title="Has conditions">
                        {(r.query_conditions?.length ?? 0) +
                          (r.header_conditions?.length ?? 0) +
                          (r.body_conditions?.length ?? 0)}{" "}
                        cond
                      </Badge>
                    )}
                  </span>
                </span>
              </button>
              <div className="flex items-center gap-0.5 opacity-100 transition-opacity sm:opacity-0 sm:group-focus-within:opacity-100 sm:group-hover:opacity-100">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Edit rule"
                  onClick={() => setEditing(r)}
                >
                  <Pencil size={16} />
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Delete rule"
                  className="hover:text-destructive"
                  onClick={() => askDelete(r)}
                >
                  <Trash2 size={16} />
                </Button>
              </div>
              <Switch
                checked={r.enabled}
                label={`${r.enabled ? "Disable" : "Enable"} ${r.method} ${r.path}`}
                onChange={() => toggle.mutate(r)}
              />
            </Card>
          </li>
        ))}
      </ul>

      {editing && (
        <RuleDrawer
          key={editing === "new" ? "new" : editing.id}
          projectId={projectId}
          rule={editing === "new" ? null : editing}
          onClose={() => setEditing(null)}
          onSaved={() => {
            toast(editing === "new" ? "Rule created" : "Rule saved");
            refresh();
            setEditing(null);
          }}
          onDelete={
            editing === "new"
              ? undefined
              : () => askDelete(editing).then(() => setEditing(null))
          }
        />
      )}
    </div>
  );
}

type DrawerProps = {
  projectId: string;
  rule: Rule | null;
  onClose: () => void;
  onSaved: () => void;
  onDelete?: () => void;
};

/** Lists omit the (large) dataset rows, so a dataset rule is fetched in full before editing. */
function RuleDrawer(props: DrawerProps) {
  const { rule, projectId, onClose } = props;
  const needsFetch = rule?.response_mode === "dataset";
  const full = useQuery({
    queryKey: ["rule", projectId, rule?.id],
    queryFn: () => rulesApi.get(projectId, rule!.id),
    enabled: needsFetch,
    gcTime: 0,
  });
  if (needsFetch && !full.data) {
    return (
      <Drawer
        title="Edit rule"
        subtitle={`${rule!.method} ${rule!.path}`}
        onClose={onClose}
      >
        <div className="space-y-3 p-5">
          <ErrorText error={full.error} />
          {!full.error &&
            [0, 1, 2].map((i) => <Skeleton key={i} className="h-24" />)}
        </div>
      </Drawer>
    );
  }
  return <RuleDrawerForm {...props} rule={full.data ?? rule} />;
}

function RuleDrawerForm({
  projectId,
  rule,
  onClose,
  onSaved,
  onDelete,
}: DrawerProps) {
  const [form, setForm] = useState<RuleInput>(rule ?? blank);
  const [datasetText, setDatasetText] = useState(() => {
    const rows = rule?.dataset ?? [];
    return rows.length
      ? JSON.stringify(rows, null, rows.length > 200 ? 0 : 2)
      : "";
  });
  const [dsConfig, setDsConfig] = useState<DatasetConfig>({
    ...DEFAULT_DATASET_CONFIG,
    ...(rule?.dataset_config ?? {}),
  });
  const deferredText = useDeferredValue(datasetText);
  const parsed = useMemo(() => parseDataset(deferredText), [deferredText]);
  const isDataset = form.response_mode === "dataset";
  const [headers, setHeaders] = useState<[string, string][]>(
    Object.entries((rule ?? blank).response_headers),
  );
  const [stateSet, setStateSet] = useState<[string, string][]>(
    Object.entries(form.state_set ?? {}),
  );
  const [tried, setTried] = useState(false);
  const bodyRef = useRef<HTMLTextAreaElement>(null);

  const input: RuleInput = {
    ...form,
    state_set: Object.fromEntries(
      stateSet.filter(([k]) => k.trim()).map(([k, v]) => [k.trim(), v]),
    ),
    response_headers: Object.fromEntries(
      headers.filter(([k]) => k.trim()).map(([k, v]) => [k.trim(), v]),
    ),
    ...(isDataset
      ? {
          dataset: parsed.rows,
          // Blank alias rows (just added, not filled in) are not sent.
          dataset_config: {
            ...dsConfig,
            param_aliases: Object.fromEntries(
              Object.entries(dsConfig.param_aliases ?? {}).filter(([k, v]) => k.trim() && v.trim()),
            ),
          },
          responses: [],
        }
      : {}),
  };
  const save = useMutation({
    mutationFn: () =>
      rule
        ? rulesApi.update(projectId, rule.id, input)
        : rulesApi.create(projectId, input),
    onSuccess: onSaved,
  });
  const set = <K extends keyof RuleInput>(k: K, v: RuleInput[K]) =>
    setForm((f) => ({ ...f, [k]: v }));

  const errors = {
    path: !form.path.startsWith("/")
      ? "Path must start with /"
      : /\s/.test(form.path)
        ? "Path must not contain spaces"
        : "",
    status:
      Number.isInteger(form.response_status) &&
      form.response_status >= 100 &&
      form.response_status <= 599
        ? ""
        : "Status must be between 100 and 599",
    delay:
      (form.delay_ms ?? 0) < 0 || (form.delay_ms ?? 0) > 60000
        ? "0 – 60000 ms"
        : "",
    dataset: isDataset
      ? parsed.error || (datasetText !== deferredText ? "Checking…" : "")
      : "",
    config:
      isDataset &&
      (!(dsConfig.default_size >= 1) ||
        !(dsConfig.max_size >= 1) ||
        dsConfig.default_size > dsConfig.max_size)
        ? "Default size must be at least 1 and not larger than max size"
        : "",
    responses:
      !isDataset &&
      (form.response_mode ?? "single") !== "single" &&
      !(form.responses ?? []).length
        ? "Add at least one response, or switch back to Single"
        : "",
  };
  const invalid = Object.values(errors).some(Boolean);
  const show = (k: keyof typeof errors) =>
    (tried || (k === "path" && form.path !== "/")) && errors[k];
  const jsonCt = headers.some(
    ([k, v]) => k.toLowerCase() === "content-type" && v.includes("json"),
  );
  const bodyWarn =
    jsonCt && !/\{\{/.test(form.response_body) && !validJson(form.response_body)
      ? "Body is not valid JSON"
      : "";

  function submit() {
    setTried(true);
    if (!invalid) save.mutate();
  }

  function insertToken(token: string) {
    const el = bodyRef.current;
    const text = `{{${token}}}`;
    if (!el) return set("response_body", form.response_body + text);
    const [s, e] = [el.selectionStart, el.selectionEnd];
    set(
      "response_body",
      form.response_body.slice(0, s) + text + form.response_body.slice(e),
    );
    requestAnimationFrame(() => {
      el.focus();
      el.setSelectionRange(s + text.length, s + text.length);
    });
  }

  const condCount =
    (form.query_conditions?.length ?? 0) +
    (form.header_conditions?.length ?? 0) +
    (form.body_conditions?.length ?? 0);
  const advancedOn = [form.delay_ms, form.fault, stateSet.length].filter(
    Boolean,
  ).length;

  return (
    <Drawer
      title={rule ? "Edit rule" : "New rule"}
      subtitle={
        rule
          ? `${rule.method} ${rule.path}`
          : "Describe the request to match and the response to return"
      }
      onClose={onClose}
      footer={
        <div className="flex items-center gap-2">
          {onDelete && (
            <Button variant="danger" onClick={onDelete}>
              <Trash2 size={16} />{" "}
              <span className="max-sm:sr-only">Delete</span>
            </Button>
          )}
          <span className="ml-auto hidden items-center gap-1 text-xs text-muted-foreground sm:flex">
            <Kbd>⌘</Kbd>
            <Kbd>↵</Kbd> to save
          </span>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button
            onClick={submit}
            disabled={save.isPending}
            className="max-sm:ml-auto"
          >
            {save.isPending ? "Saving…" : rule ? "Save changes" : "Create rule"}
          </Button>
        </div>
      }
    >
      <form
        className="space-y-4 p-5"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
            e.preventDefault();
            submit();
          }
        }}
      >
        <Section
          title="Request match"
          description="Which requests this rule answers."
        >
          <div className="flex flex-wrap gap-3">
            <div className="w-32 max-sm:w-full">
              <Label>Method</Label>
              <Select
                value={form.method}
                onChange={(e) => set("method", e.target.value)}
              >
                {METHODS.map((m) => (
                  <option key={m}>{m}</option>
                ))}
              </Select>
            </div>
            <div className="min-w-48 flex-1">
              <Label>Path</Label>
              <Input
                className="font-mono"
                autoFocus={!rule}
                value={form.path}
                placeholder="/users/:id"
                aria-invalid={!!show("path")}
                onChange={(e) => set("path", e.target.value)}
              />
              <FieldError>{show("path")}</FieldError>
            </div>
            <div className="w-28 max-sm:w-full">
              <Label hint="Higher wins">Priority</Label>
              <Input
                type="number"
                value={form.priority ?? 0}
                onChange={(e) => set("priority", Number(e.target.value))}
              />
            </div>
          </div>
          <p className="-mt-1 text-xs text-muted-foreground">
            Use{" "}
            <code className="font-mono text-secondary-foreground">:name</code>{" "}
            for path params, e.g.{" "}
            <code className="font-mono text-secondary-foreground">
              /users/:id
            </code>
            .
          </p>
        </Section>

        <Section
          title="Conditions"
          collapsible
          defaultOpen={condCount > 0}
          summary={
            condCount > 0 ? (
              <Badge>{condCount}</Badge>
            ) : (
              <span className="text-xs text-muted-foreground">optional</span>
            )
          }
          description="All conditions must match. Add them to answer differently depending on query, headers or body."
        >
          <CondList
            title="Query"
            noun="query"
            value={form.query_conditions ?? []}
            onChange={(v) => set("query_conditions", v)}
          />
          <CondList
            title="Headers"
            noun="header"
            value={form.header_conditions ?? []}
            onChange={(v) => set("header_conditions", v)}
          />
          <BodyCondList
            value={form.body_conditions ?? []}
            onChange={(v) => set("body_conditions", v)}
          />
        </Section>

        <Section title="Response" description="What the caller gets back.">
          <div className="flex flex-wrap gap-3">
            <div className="w-28 max-sm:w-full">
              <Label>Status</Label>
              <Input
                type="number"
                min={100}
                max={599}
                aria-invalid={!!show("status")}
                value={form.response_status}
                onChange={(e) => set("response_status", Number(e.target.value))}
              />
              <FieldError>{show("status")}</FieldError>
            </div>
            <div className="w-40 max-sm:w-full">
              <Label>Mode</Label>
              <Select
                value={form.response_mode ?? "single"}
                onChange={(e) =>
                  set("response_mode", e.target.value as ResponseMode)
                }
              >
                <option value="single">Single</option>
                <option value="sequence">Sequence</option>
                <option value="cycle">Cycle</option>
                <option value="dataset">Dataset (paginated list)</option>
              </Select>
            </div>
          </div>

          {isDataset && (
            <>
              <DatasetEditor
                projectId={projectId}
                path={form.path}
                text={datasetText}
                onText={setDatasetText}
                parsed={parsed}
                config={dsConfig}
                onConfig={setDsConfig}
              />
              <FieldError>{show("config")}</FieldError>
            </>
          )}

          {!isDataset && (form.response_mode ?? "single") !== "single" && (
            <>
              <ResponsesEditor
                mode={form.response_mode!}
                value={form.responses ?? []}
                onChange={(v) => set("responses", v)}
              />
              <FieldError>{show("responses")}</FieldError>
            </>
          )}

          <div>
            <Label>Headers</Label>
            <div className="space-y-2">
              {headers.map(([k, v], i) => (
                <div key={i} className="flex gap-2">
                  <Input
                    aria-label="Header name"
                    placeholder="Header"
                    value={k}
                    onChange={(e) =>
                      setHeaders(
                        headers.map((h, j) =>
                          j === i ? [e.target.value, h[1]] : h,
                        ),
                      )
                    }
                  />
                  <Input
                    aria-label="Header value"
                    placeholder="Value"
                    value={v}
                    onChange={(e) =>
                      setHeaders(
                        headers.map((h, j) =>
                          j === i ? [h[0], e.target.value] : h,
                        ),
                      )
                    }
                  />
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Remove header"
                    onClick={() =>
                      setHeaders(headers.filter((_, j) => j !== i))
                    }
                  >
                    <X size={16} />
                  </Button>
                </div>
              ))}
              <Button
                variant="outline"
                size="sm"
                onClick={() => setHeaders([...headers, ["", ""]])}
              >
                <Plus size={14} /> Add header
              </Button>
            </div>
          </div>

          {!isDataset && (
            <div>
              <div className="flex items-center justify-between gap-2">
                <Label>Body</Label>
                <BeautifyButton
                  value={form.response_body}
                  onChange={(v) => set("response_body", v)}
                />
              </div>
              <Textarea
                ref={bodyRef}
                rows={10}
                spellCheck={false}
                value={form.response_body}
                onChange={(e) => set("response_body", e.target.value)}
              />
              {bodyWarn && (
                <p className="mt-1.5 flex items-center gap-1.5 text-xs text-warning">
                  <AlertTriangle size={13} /> {bodyWarn}
                </p>
              )}
              <PlaceholderHelper onInsert={insertToken} />
            </div>
          )}
        </Section>

        <Section
          title="Advanced"
          collapsible
          defaultOpen={advancedOn > 0}
          summary={
            advancedOn > 0 ? (
              <Badge>{advancedOn} on</Badge>
            ) : (
              <span className="text-xs text-muted-foreground">
                delay, faults, state
              </span>
            )
          }
        >
          <div className="flex flex-wrap gap-3">
            <div className="w-36 max-sm:w-full">
              <Label hint="0 – 60000">Delay (ms)</Label>
              <Input
                type="number"
                min={0}
                aria-invalid={!!show("delay")}
                value={form.delay_ms ?? 0}
                onChange={(e) => set("delay_ms", Number(e.target.value))}
              />
              <FieldError>{show("delay")}</FieldError>
            </div>
            <div className="min-w-48 flex-1">
              <Label hint="Simulate a broken upstream">Fault</Label>
              <Select
                value={form.fault ?? ""}
                onChange={(e) => set("fault", e.target.value)}
              >
                {FAULTS.map(([v, l]) => (
                  <option key={v} value={v}>
                    {l}
                  </option>
                ))}
              </Select>
            </div>
          </div>
          <div>
            <Label
              hint={
                <>
                  After a match, save values to read later with{" "}
                  {"{{state.key}}"}.
                </>
              }
            >
              State set
            </Label>
            <div className="space-y-2">
              {stateSet.map(([k, v], i) => (
                <div key={i} className="flex gap-2">
                  <Input
                    aria-label="State key"
                    placeholder="key"
                    className="w-2/5"
                    value={k}
                    onChange={(e) =>
                      setStateSet(
                        stateSet.map((r, j) =>
                          j === i ? [e.target.value, r[1]] : r,
                        ),
                      )
                    }
                  />
                  <Input
                    aria-label="State value template"
                    className="font-mono"
                    placeholder="{{request.body.name}}"
                    value={v}
                    onChange={(e) =>
                      setStateSet(
                        stateSet.map((r, j) =>
                          j === i ? [r[0], e.target.value] : r,
                        ),
                      )
                    }
                  />
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Remove state value"
                    onClick={() =>
                      setStateSet(stateSet.filter((_, j) => j !== i))
                    }
                  >
                    <X size={16} />
                  </Button>
                </div>
              ))}
              <Button
                variant="outline"
                size="sm"
                onClick={() => setStateSet([...stateSet, ["", ""]])}
              >
                <Plus size={14} /> Add state value
              </Button>
            </div>
          </div>
        </Section>

        <ErrorText error={save.error} />
        {tried && invalid && (
          <p className="text-sm text-destructive">
            Fix the highlighted fields to continue.
          </p>
        )}
      </form>
    </Drawer>
  );
}

function validJson(s: string) {
  try {
    JSON.parse(s);
    return true;
  } catch {
    return false;
  }
}

function BeautifyButton({
  value,
  onChange,
}: {
  value: string;
  onChange: (v: string) => void;
}) {
  const pretty = formatJson(value);
  return (
    <Button
      variant="ghost"
      size="sm"
      className="mb-1"
      disabled={pretty === null || pretty === value}
      title={pretty === null ? "Body is not valid JSON" : undefined}
      onClick={() => onChange(pretty!)}
    >
      <Braces size={14} /> Beautify
    </Button>
  );
}

function PlaceholderHelper({
  onInsert,
}: {
  onInsert: (token: string) => void;
}) {
  return (
    <div className="mt-2.5">
      <div className="mb-1.5 flex items-center gap-1.5 text-xs text-muted-foreground">
        Click to insert a placeholder at the cursor:
      </div>
      <div className="flex flex-wrap gap-1.5">
        {CHIPS.map((c) => (
          <button
            key={c}
            type="button"
            onClick={() => onInsert(c)}
            className="inline-flex h-8 cursor-pointer items-center rounded-md border border-border-strong bg-background px-2 font-mono text-[11px] text-secondary-foreground transition-colors hover:border-primary/60 hover:bg-accent-soft hover:text-accent-text"
          >
            {`{{${c}}}`}
          </button>
        ))}
      </div>
      <details className="mt-2 text-xs text-muted-foreground">
        <summary className="inline-block cursor-pointer py-1 hover:text-foreground">
          All placeholders
        </summary>
        <ul className="mt-1 space-y-1 rounded-lg border bg-background p-3">
          {CHEATS.map(([code, d]) => (
            <li key={code}>
              <code className="font-mono text-secondary-foreground">
                {code}
              </code>{" "}
              — {d}
            </li>
          ))}
        </ul>
      </details>
    </div>
  );
}

function ResponsesEditor({
  mode,
  value,
  onChange,
}: {
  mode: ResponseMode;
  value: RuleResponse[];
  onChange: (v: RuleResponse[]) => void;
}) {
  const patch = (i: number, p: Partial<RuleResponse>) =>
    onChange(value.map((r, j) => (j === i ? { ...r, ...p } : r)));
  return (
    <div>
      <Label hint="These replace the single response above.">
        Responses —{" "}
        {mode === "sequence"
          ? "served in order, the last one repeats"
          : "served in order, then loops"}
      </Label>
      <div className="space-y-3">
        {value.map((r, i) => (
          <div
            key={i}
            className="space-y-2 rounded-lg border bg-background p-3"
          >
            <div className="flex flex-wrap items-center gap-2">
              <span className="flex h-7 w-7 items-center justify-center rounded-full bg-accent-soft font-mono text-xs text-accent-text">
                {i + 1}
              </span>
              <Input
                className="w-24"
                type="number"
                min={100}
                max={599}
                aria-label="Status"
                value={r.status}
                onChange={(e) => patch(i, { status: Number(e.target.value) })}
              />
              <Input
                className="w-28"
                type="number"
                min={0}
                aria-label="Delay in ms"
                title="Delay before this response (ms)"
                placeholder="delay ms"
                value={r.delay_ms ?? 0}
                onChange={(e) => patch(i, { delay_ms: Number(e.target.value) })}
              />
              <Input
                className="min-w-40 flex-1 font-mono"
                aria-label="Headers as JSON"
                placeholder='Headers JSON, e.g. {"Content-Type":"application/json"}'
                defaultValue={JSON.stringify(r.headers ?? {})}
                onBlur={(e) => {
                  try {
                    patch(i, { headers: JSON.parse(e.target.value || "{}") });
                  } catch {
                    /* keep previous headers */
                  }
                }}
              />
              <Button
                variant="ghost"
                size="icon"
                aria-label="Remove response"
                onClick={() => onChange(value.filter((_, j) => j !== i))}
              >
                <X size={16} />
              </Button>
            </div>
            <div className="flex justify-end">
              <BeautifyButton
                value={r.body}
                onChange={(v) => patch(i, { body: v })}
              />
            </div>
            <Textarea
              rows={4}
              spellCheck={false}
              aria-label="Body"
              value={r.body}
              onChange={(e) => patch(i, { body: e.target.value })}
            />
          </div>
        ))}
        <Button
          variant="outline"
          size="sm"
          onClick={() =>
            onChange([
              ...value,
              {
                status: 200,
                headers: { "Content-Type": "application/json" },
                body: "{}",
              },
            ])
          }
        >
          <Plus size={14} /> Add response
        </Button>
      </div>
    </div>
  );
}

function CondList({
  title,
  noun,
  value,
  onChange,
}: {
  title: string;
  noun: string;
  value: Cond[];
  onChange: (v: Cond[]) => void;
}) {
  const patch = (i: number, p: Partial<Cond>) =>
    onChange(value.map((c, j) => (j === i ? { ...c, ...p } : c)));
  return (
    <div>
      <Label>{title}</Label>
      <div className="space-y-2">
        {value.map((c, i) => (
          <div key={i} className="flex flex-wrap gap-2 sm:flex-nowrap">
            <Input
              aria-label="Name"
              placeholder="name"
              className="min-w-28 flex-1"
              value={c.name}
              onChange={(e) => patch(i, { name: e.target.value })}
            />
            <Select
              className="w-32 shrink-0"
              aria-label="Operator"
              value={c.op}
              onChange={(e) => patch(i, { op: e.target.value as Cond["op"] })}
            >
              {OPS.map((o) => (
                <option key={o}>{o}</option>
              ))}
            </Select>
            <Input
              aria-label="Value"
              className="min-w-28 flex-1"
              placeholder="value"
              disabled={c.op === "exists"}
              value={c.value}
              onChange={(e) => patch(i, { value: e.target.value })}
            />
            <Button
              variant="ghost"
              size="icon"
              aria-label="Remove condition"
              onClick={() => onChange(value.filter((_, j) => j !== i))}
            >
              <X size={16} />
            </Button>
          </div>
        ))}
        <Button
          variant="outline"
          size="sm"
          onClick={() =>
            onChange([...value, { name: "", op: "equals", value: "" }])
          }
        >
          <Plus size={14} /> Add {noun} condition
        </Button>
      </div>
    </div>
  );
}

function BodyCondList({
  value,
  onChange,
}: {
  value: BodyCond[];
  onChange: (v: BodyCond[]) => void;
}) {
  const patch = (i: number, p: Partial<BodyCond>) =>
    onChange(value.map((c, j) => (j === i ? { ...c, ...p } : c)));
  return (
    <div>
      <Label hint="The request body must satisfy all of them, otherwise the caller gets a 400.">
        Body
      </Label>
      <div className="space-y-2">
        {value.map((c, i) => (
          <div key={i} className="flex flex-wrap gap-2 sm:flex-nowrap">
            <Select
              className="w-44 shrink-0"
              aria-label="Operator"
              value={c.op}
              onChange={(e) =>
                patch(i, { op: e.target.value as BodyCond["op"] })
              }
            >
              {BODY_OPS.map((o) => (
                <option key={o}>{o}</option>
              ))}
            </Select>
            <Input
              aria-label="JSON path"
              className="min-w-28 flex-1 font-mono"
              placeholder="$.user.id"
              disabled={c.op !== "json_path_equals"}
              value={c.path}
              onChange={(e) => patch(i, { path: e.target.value })}
            />
            <Input
              aria-label="Value"
              className="min-w-28 flex-1"
              placeholder="value"
              value={c.value}
              onChange={(e) => patch(i, { value: e.target.value })}
            />
            <Button
              variant="ghost"
              size="icon"
              aria-label="Remove condition"
              onClick={() => onChange(value.filter((_, j) => j !== i))}
            >
              <X size={16} />
            </Button>
          </div>
        ))}
        <Button
          variant="outline"
          size="sm"
          onClick={() =>
            onChange([...value, { op: "contains", path: "", value: "" }])
          }
        >
          <Plus size={14} /> Add body condition
        </Button>
      </div>
    </div>
  );
}
