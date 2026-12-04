import { useRef } from "react";
import { AlignLeft, Eraser, Plus, Sparkles, Trash2, Upload } from "lucide-react";
import {
  DEFAULT_DATASET_CONFIG,
  type DatasetConfig,
  type DatasetRow,
} from "@/lib/api";
import {
  Badge,
  Button,
  CopyButton,
  Input,
  Label,
  Select,
  Textarea,
} from "@/components/ui";
import { useToast } from "@/components/feedback";

export const MAX_ROWS = 10000;
export const MAX_BYTES = 5 << 20;

export type ParsedDataset = {
  rows: DatasetRow[];
  error: string;
  bytes: number;
};

/** Checks the editor text: a JSON array of objects within the server limits. */
export function parseDataset(text: string): ParsedDataset {
  const bytes = new Blob([text]).size;
  if (!text.trim()) return { rows: [], error: "", bytes };
  let v: unknown;
  try {
    v = JSON.parse(text);
  } catch (e) {
    return {
      rows: [],
      error: `Not valid JSON: ${e instanceof Error ? e.message : "parse error"}`,
      bytes,
    };
  }
  if (!Array.isArray(v))
    return {
      rows: [],
      error: "Must be a JSON array, e.g. [ { … }, { … } ]",
      bytes,
    };
  const bad = v.findIndex(
    (r) => r === null || typeof r !== "object" || Array.isArray(r),
  );
  if (bad >= 0)
    return { rows: [], error: `Row ${bad + 1} is not an object`, bytes };
  if (v.length > MAX_ROWS)
    return {
      rows: [],
      error: `At most ${MAX_ROWS.toLocaleString()} rows (got ${v.length.toLocaleString()})`,
      bytes,
    };
  if (bytes > MAX_BYTES) return { rows: [], error: "At most 5 MB", bytes };
  return { rows: v as DatasetRow[], error: "", bytes };
}

const NAMES = [
  "Ayu Lestari",
  "Budi Santoso",
  "Citra Dewi",
  "Dimas Pratama",
  "Eka Wulandari",
  "Fajar Nugraha",
  "Gita Permata",
  "Hadi Kusuma",
];
const STATUSES = ["paid", "pending", "failed"];

export function sampleRows(n = 50): DatasetRow[] {
  return Array.from({ length: n }, (_, i) => {
    const day = new Date(Date.UTC(2026, 0, 1) + i * 86_400_000);
    return {
      id: i + 1,
      order_no: `ORD-${String(1000 + i)}`,
      customer: NAMES[i % NAMES.length],
      status: STATUSES[i % STATUSES.length],
      amount: (i + 1) * 15000,
      created_at: day.toISOString().slice(0, 10),
    };
  });
}

export function formatBytes(n: number) {
  return n < 1024
    ? `${n} B`
    : n < 1 << 20
      ? `${(n / 1024).toFixed(1)} KB`
      : `${(n / (1 << 20)).toFixed(2)} MB`;
}

function previewColumns(rows: DatasetRow[]) {
  const cols: string[] = [];
  for (const r of rows.slice(0, 5))
    for (const k of Object.keys(r)) if (!cols.includes(k)) cols.push(k);
  return cols;
}

function cell(v: unknown) {
  if (v === null || v === undefined) return "—";
  const s = typeof v === "object" ? JSON.stringify(v) : String(v);
  return s.length > 28 ? s.slice(0, 27) + "…" : s;
}

/** Example query strings built from the first row, so the hints use real field names. */
function exampleQueries(rows: DatasetRow[], c: DatasetConfig) {
  const first = rows[0] ?? {};
  const entries = Object.entries(first);
  const text = entries.find(
    ([k, v]) => typeof v === "string" && k !== c.id_field,
  );
  const num = entries.find(([, v]) => typeof v === "number");
  const out: [string, string][] = [
    ["Page 2, 20 per page", `?${c.page_param}=2&${c.size_param}=20`],
    [
      "Search",
      `?${c.search_param}=${text ? String(text[1]).split(" ")[0] : "foo"}`,
    ],
  ];
  if (text)
    out.push([
      `Filter by ${text[0]}`,
      `?${text[0]}=${encodeURIComponent(String(text[1]))}`,
    ]);
  if (num) {
    out.push([
      `${num[0]} range`,
      `?${num[0]}_gte=${num[1]}&${num[0]}_lte=${Number(num[1]) * 5}`,
    ]);
    out.push([
      `Sort by ${num[0]}, highest first`,
      `?${c.sort_param}=-${num[0]}`,
    ]);
  } else if (entries[0])
    out.push(["Sort", `?${c.sort_param}=-${entries[0][0]}`]);
  return out;
}

export function DatasetEditor({
  projectId,
  path,
  text,
  onText,
  parsed,
  config,
  onConfig,
}: {
  projectId: string;
  path: string;
  text: string;
  onText: (t: string) => void;
  parsed: ParsedDataset;
  config: DatasetConfig;
  onConfig: (c: DatasetConfig) => void;
}) {
  const toast = useToast();
  const fileRef = useRef<HTMLInputElement>(null);
  const set = <K extends keyof DatasetConfig>(k: K, v: DatasetConfig[K]) =>
    onConfig({ ...config, [k]: v });
  const num =
    (k: "default_size" | "max_size") =>
    (e: React.ChangeEvent<HTMLInputElement>) =>
      set(k, Number(e.target.value));

  async function onFile(file: File | undefined) {
    if (!file) return;
    const raw = await file.text();
    try {
      let v: unknown = JSON.parse(raw);
      if (v && typeof v === "object" && !Array.isArray(v)) {
        // Accept { "data": [ … ] } style exports: use the only array of objects inside.
        const arrays = Object.entries(v).filter(([, x]) => Array.isArray(x));
        if (arrays.length === 1) {
          toast(`Used the "${arrays[0][0]}" array from the file`);
          v = arrays[0][1];
        }
      }
      onText(
        JSON.stringify(v, null, Array.isArray(v) && v.length > 200 ? 0 : 2),
      );
    } catch {
      onText(raw); // let the validator explain what is wrong
    }
    if (fileRef.current) fileRef.current.value = "";
  }

  const cols = previewColumns(parsed.rows);
  const shownCols = cols.slice(0, 6);
  const hasIdParam = /:[A-Za-z_]/.test(path);
  const mockBase = `/mock/${projectId}${path}`;
  const examples = exampleQueries(parsed.rows, config);

  return (
    <div className="space-y-4">
      <div>
        <Label hint="One rule answers every page, search and filter. Up to 10,000 rows / 5 MB.">
          Dataset (JSON array of objects)
        </Label>
        <div className="mb-2 flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => fileRef.current?.click()}
          >
            <Upload size={14} /> Upload .json
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={() => onText(JSON.stringify(sampleRows(), null, 2))}
          >
            <Sparkles size={14} /> Load sample (50 rows)
          </Button>
          <Button
            variant="ghost"
            size="sm"
            disabled={!parsed.rows.length}
            onClick={() => onText(JSON.stringify(parsed.rows, null, 2))}
          >
            <AlignLeft size={14} /> Format
          </Button>
          <Button
            variant="ghost"
            size="sm"
            disabled={!text}
            onClick={() => onText("")}
          >
            <Eraser size={14} /> Clear
          </Button>
          <input
            ref={fileRef}
            type="file"
            accept=".json,application/json"
            hidden
            onChange={(e) => onFile(e.target.files?.[0])}
          />
          <span className="ml-auto text-xs">
            {parsed.error ? (
              <span className="text-destructive">Invalid</span>
            ) : (
              <Badge className="bg-success/12 text-success">
                {parsed.rows.length.toLocaleString()} rows ·{" "}
                {formatBytes(parsed.bytes)}
              </Badge>
            )}
          </span>
        </div>
        <Textarea
          rows={9}
          spellCheck={false}
          aria-label="Dataset JSON"
          aria-invalid={!!parsed.error}
          placeholder='[ { "id": 1, "name": "Ayu", "status": "paid" }, … ]'
          value={text}
          onChange={(e) => onText(e.target.value)}
        />
        {parsed.error && (
          <p role="alert" className="mt-1.5 text-xs text-destructive">
            {parsed.error}
          </p>
        )}
      </div>

      {shownCols.length > 0 && (
        <div>
          <div className="mb-1.5 text-xs font-medium text-secondary-foreground">
            Preview — first {Math.min(5, parsed.rows.length)} of{" "}
            {parsed.rows.length.toLocaleString()} rows
          </div>
          <div className="overflow-x-auto rounded-lg border">
            <table className="w-full text-left text-xs">
              <thead className="bg-muted text-muted-foreground">
                <tr>
                  {shownCols.map((c) => (
                    <th
                      key={c}
                      className="px-2.5 py-1.5 font-mono font-medium whitespace-nowrap"
                    >
                      {c}
                    </th>
                  ))}
                  {cols.length > shownCols.length && (
                    <th className="px-2.5 py-1.5 font-normal">
                      +{cols.length - shownCols.length} more
                    </th>
                  )}
                </tr>
              </thead>
              <tbody>
                {parsed.rows.slice(0, 5).map((r, i) => (
                  <tr key={i} className="border-t">
                    {shownCols.map((c) => (
                      <td
                        key={c}
                        className="px-2.5 py-1.5 font-mono whitespace-nowrap"
                      >
                        {cell(r[c])}
                      </td>
                    ))}
                    {cols.length > shownCols.length && <td />}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <div>
          <Label>Page param</Label>
          <Input
            className="font-mono"
            value={config.page_param}
            onChange={(e) => set("page_param", e.target.value)}
          />
        </div>
        <div>
          <Label>Size param</Label>
          <Input
            className="font-mono"
            value={config.size_param}
            onChange={(e) => set("size_param", e.target.value)}
          />
        </div>
        <div>
          <Label>Default size</Label>
          <Input
            type="number"
            min={1}
            value={config.default_size}
            onChange={num("default_size")}
          />
        </div>
        <div>
          <Label hint="Larger sizes are clamped">Max size</Label>
          <Input
            type="number"
            min={1}
            max={1000}
            value={config.max_size}
            onChange={num("max_size")}
          />
        </div>
        <div>
          <Label>Search param</Label>
          <Input
            className="font-mono"
            value={config.search_param}
            onChange={(e) => set("search_param", e.target.value)}
          />
        </div>
        <div className="col-span-2">
          <Label hint="Empty = all text and number fields">Search fields</Label>
          <Input
            className="font-mono"
            placeholder="name, email"
            value={config.search_fields.join(", ")}
            onChange={(e) =>
              set(
                "search_fields",
                e.target.value
                  .split(",")
                  .map((s) => s.trim())
                  .filter(Boolean),
              )
            }
          />
        </div>
        <div>
          <Label hint="?sort=-field, or ?sort=desc&sort_by=field">Sort param</Label>
          <Input
            className="font-mono"
            value={config.sort_param}
            onChange={(e) => set("sort_param", e.target.value)}
          />
        </div>
        <div>
          <Label hint="Field to sort by; the sort param then holds asc / desc">
            Sort-by param
          </Label>
          <Input
            className="font-mono"
            value={config.sort_by_param}
            onChange={(e) => set("sort_by_param", e.target.value)}
          />
        </div>
        <div className="col-span-2 sm:col-span-2">
          <Label
            hint={
              hasIdParam
                ? "Used for the :param in the path"
                : "Only used when the path has a :param"
            }
          >
            ID field
          </Label>
          <Input
            className="font-mono"
            value={config.id_field}
            onChange={(e) => set("id_field", e.target.value)}
          />
        </div>
        <div className="col-span-2 sm:col-span-2">
          <Label>Response shape</Label>
          <Select
            value={config.envelope}
            onChange={(e) =>
              set("envelope", e.target.value as DatasetConfig["envelope"])
            }
          >
            <option value="default">
              Envelope — {"{ data, page, size, total, total_pages, has_next }"}
            </option>
            <option value="bare">Bare array + X-Total-Count headers</option>
          </Select>
        </div>
      </div>

      {config.envelope === "default" && (
        <div className="max-w-sm">
          <Label hint='Set e.g. "pagination" to nest page, total, has_next… under it'>
            Pagination object key
          </Label>
          <Input
            className="font-mono"
            placeholder="(flat — leave empty)"
            value={config.pagination_key}
            onChange={(e) => set("pagination_key", e.target.value)}
          />
        </div>
      )}

      <QueryMapping config={config} onConfig={onConfig} />

      {config.envelope === "default" && (
        <details className="text-xs text-muted-foreground">
          <summary className="inline-block cursor-pointer py-1 hover:text-foreground">
            Rename envelope keys
          </summary>
          <div className="mt-2 grid grid-cols-2 gap-3 sm:grid-cols-4">
            {(
              [
                ["data_key", "Rows"],
                ["page_key", "Page"],
                ["size_key", "Size"],
                ["total_key", "Total"],
                ["total_pages_key", "Total pages"],
                ["has_next_key", "Has next"],
                ["has_prev_key", "Has prev"],
              ] as const
            ).map(([k, label]) => (
              <div key={k}>
                <Label>{label}</Label>
                <Input
                  className="font-mono"
                  value={config[k]}
                  onChange={(e) => set(k, e.target.value)}
                />
              </div>
            ))}
            <div className="col-span-full">
              <Button
                variant="ghost"
                size="sm"
                onClick={() =>
                  onConfig({ ...config, ...pickKeys(DEFAULT_DATASET_CONFIG) })
                }
              >
                Reset key names
              </Button>
            </div>
          </div>
        </details>
      )}

      <div className="rounded-lg border bg-background p-3">
        <div className="mb-2 text-xs font-medium text-secondary-foreground">
          Try it
        </div>
        <ul className="space-y-1.5">
          {!hasIdParam &&
            examples.map(([label, qs]) => (
              <li
                key={qs}
                className="flex flex-wrap items-center gap-x-3 gap-y-1"
              >
                <span className="w-44 shrink-0 text-xs text-muted-foreground">
                  {label}
                </span>
                <code className="min-w-0 flex-1 font-mono text-[11px] break-all text-secondary-foreground">
                  {mockBase}
                  {qs}
                </code>
                <CopyButton
                  text={`${window.location.origin}${mockBase}${qs}`}
                />
              </li>
            ))}
          {hasIdParam && (
            <li className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span className="w-44 shrink-0 text-xs text-muted-foreground">
                One row by {config.id_field || "id"}
              </span>
              <code className="min-w-0 flex-1 font-mono text-[11px] break-all text-secondary-foreground">
                {mockBase.replace(/:[A-Za-z_]\w*/, "1")}
              </code>
              <CopyButton
                text={`${window.location.origin}${mockBase.replace(/:[A-Za-z_]\w*/, "1")}`}
              />
            </li>
          )}
        </ul>
        <p className="mt-2 text-xs text-muted-foreground">
          Any query param that matches a field filters on it (comma = OR).
          Suffixes:{" "}
          <code className="font-mono">_gte _lte _gt _lt _ne _contains</code>.
          Unknown params are ignored.
        </p>
      </div>
    </div>
  );
}

function pickKeys(c: DatasetConfig) {
  return {
    data_key: c.data_key,
    page_key: c.page_key,
    size_key: c.size_key,
    total_key: c.total_key,
    total_pages_key: c.total_pages_key,
    has_next_key: c.has_next_key,
    has_prev_key: c.has_prev_key,
  };
}

/** Param aliases and contains-style fields, for frontends whose query names differ from the row fields. */
function QueryMapping({
  config,
  onConfig,
}: {
  config: DatasetConfig;
  onConfig: (c: DatasetConfig) => void;
}) {
  const aliases = Object.entries(config.param_aliases ?? {});
  const setAliases = (rows: [string, string][]) =>
    onConfig({ ...config, param_aliases: Object.fromEntries(rows) });
  // Rows are edited as pairs; an empty key stays in the list until it is filled in.
  const edit = (i: number, pos: 0 | 1, v: string) =>
    setAliases(aliases.map((r, j) => (j === i ? (pos === 0 ? [v, r[1]] : [r[0], v]) : r)) as [string, string][]);
  return (
    <details
      className="text-xs text-muted-foreground"
      open={aliases.length > 0 || config.contains_fields.length > 0}
    >
      <summary className="inline-block cursor-pointer py-1 hover:text-foreground">
        Match your frontend&apos;s query names
      </summary>
      <div className="mt-2 space-y-4">
        <div>
          <Label hint="e.g. statuses → status, so ?statuses=paid&statuses=pending filters the status field">
            Param aliases
          </Label>
          <ul className="space-y-2">
            {aliases.map(([from, to], i) => (
              <li key={i} className="flex items-center gap-2">
                <Input
                  className="font-mono"
                  placeholder="query param"
                  aria-label="Query param"
                  value={from}
                  onChange={(e) => edit(i, 0, e.target.value)}
                />
                <span aria-hidden>→</span>
                <Input
                  className="font-mono"
                  placeholder="field"
                  aria-label="Row field"
                  value={to}
                  onChange={(e) => edit(i, 1, e.target.value)}
                />
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Remove alias"
                  onClick={() => setAliases(aliases.filter((_, j) => j !== i))}
                >
                  <Trash2 size={16} />
                </Button>
              </li>
            ))}
          </ul>
          <Button
            variant="ghost"
            size="sm"
            className="mt-1"
            onClick={() => setAliases([...aliases, ["", ""]])}
          >
            <Plus size={14} /> Add alias
          </Button>
        </div>
        <div className="max-w-sm">
          <Label hint="?field=abc then matches rows containing abc (case-insensitive) instead of equal to abc">
            Contains-match fields
          </Label>
          <Input
            className="font-mono"
            placeholder="transaction_id, order_id"
            value={config.contains_fields.join(", ")}
            onChange={(e) =>
              onConfig({
                ...config,
                contains_fields: e.target.value
                  .split(",")
                  .map((s) => s.trim())
                  .filter(Boolean),
              })
            }
          />
        </div>
      </div>
    </details>
  );
}
