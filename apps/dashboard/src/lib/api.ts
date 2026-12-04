// API client. The access token lives in memory only; the refresh token is an
// HttpOnly cookie that the server reads on /auth/refresh.

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

let accessToken: string | null = null;
let onSessionLost: () => void = () => {};
let refreshing: Promise<boolean> | null = null;

export function setSessionLostHandler(fn: () => void) {
  onSessionLost = fn;
}

export const getAccessToken = () => accessToken;

async function errorFrom(res: Response): Promise<ApiError> {
  let msg = res.statusText;
  try {
    const body = await res.json();
    if (body?.error) msg = body.error;
  } catch {
    /* not JSON */
  }
  return new ApiError(res.status, msg);
}

function storeToken(body: { access_token?: string }) {
  accessToken = body.access_token ?? null;
}

export async function login(email: string, password: string) {
  const res = await fetch("/auth/login", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password }),
  });
  if (!res.ok) throw await errorFrom(res);
  storeToken(await res.json());
}

export async function register(email: string, password: string) {
  const res = await fetch("/auth/register", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password }),
  });
  if (!res.ok) throw await errorFrom(res);
}

/** Gets a new access token from the refresh cookie. Concurrent calls share one request. */
export function refresh(): Promise<boolean> {
  refreshing ??= fetch("/auth/refresh", { method: "POST" })
    .then(async (res) => {
      if (!res.ok) {
        accessToken = null;
        return false;
      }
      storeToken(await res.json());
      return true;
    })
    .catch(() => false)
    .finally(() => {
      refreshing = null;
    });
  return refreshing;
}

export async function logout() {
  await fetch("/auth/logout", { method: "POST" }).catch(() => {});
  accessToken = null;
}

export async function authFetch(
  path: string,
  init: RequestInit = {},
): Promise<Response> {
  const send = () =>
    fetch(path, {
      ...init,
      headers: {
        ...(init.body ? { "Content-Type": "application/json" } : {}),
        ...init.headers,
        Authorization: `Bearer ${accessToken ?? ""}`,
      },
    });
  let res = await send();
  if (res.status === 401) {
    if (await refresh()) {
      res = await send();
    } else {
      onSessionLost();
    }
  }
  return res;
}

export async function api<T>(
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  const res = await authFetch(`/api${path}`, {
    method,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!res.ok) throw await errorFrom(res);
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

// ---- types ----
export type Project = {
  id: string;
  name: string;
  proxy_url?: string;
  owner_id?: string;
  role?: string;
};

export type Cond = {
  name: string;
  op: "equals" | "contains" | "exists" | "regex";
  value: string;
};
export type BodyCond = {
  op: "contains" | "json_path_equals" | "regex";
  path: string;
  value: string;
};
export type RuleResponse = {
  status: number;
  headers: Record<string, string>;
  body: string;
  delay_ms?: number;
};
export type ResponseMode = "single" | "sequence" | "cycle" | "dataset";
export type DatasetRow = Record<string, unknown>;
export type DatasetConfig = {
  page_param: string;
  size_param: string;
  default_size: number;
  max_size: number;
  search_param: string;
  search_fields: string[];
  sort_param: string;
  envelope: "default" | "bare";
  data_key: string;
  total_key: string;
  page_key: string;
  size_key: string;
  total_pages_key: string;
  id_field: string;
  /** Empty = flat envelope; otherwise page/size/total/has_next… nest under this key. */
  pagination_key: string;
  has_next_key: string;
  has_prev_key: string;
  /** Query param holding the field(s) to sort by; `sort` then carries asc|desc. */
  sort_by_param: string;
  /** Incoming query param → field name, e.g. statuses → status. */
  param_aliases: Record<string, string>;
  /** Fields where ?field=value is a contains match instead of equality. */
  contains_fields: string[];
};
export const DEFAULT_DATASET_CONFIG: DatasetConfig = {
  page_param: "page",
  size_param: "size",
  default_size: 10,
  max_size: 100,
  search_param: "q",
  search_fields: [],
  sort_param: "sort",
  envelope: "default",
  data_key: "data",
  total_key: "total",
  page_key: "page",
  size_key: "size",
  total_pages_key: "total_pages",
  id_field: "id",
  pagination_key: "",
  has_next_key: "has_next",
  has_prev_key: "has_prev",
  sort_by_param: "sort_by",
  param_aliases: {},
  contains_fields: [],
};

export type Rule = {
  id: string;
  project_id: string;
  method: string;
  path: string;
  response_status: number;
  response_headers: Record<string, string>;
  response_body: string;
  enabled: boolean;
  priority?: number;
  delay_ms?: number;
  fault?: string;
  response_mode?: ResponseMode;
  responses?: RuleResponse[];
  query_conditions?: Cond[];
  header_conditions?: Cond[];
  body_conditions?: BodyCond[];
  state_set?: Record<string, string>;
  /** Only returned by GET of a single rule; lists carry dataset_size instead. */
  dataset?: DatasetRow[];
  dataset_config?: DatasetConfig;
  dataset_size?: number;
};
export type RuleInput = Omit<Rule, "id" | "project_id" | "dataset_size">;

export type Channel = {
  id: string;
  project_id: string;
  name: string;
  path: string;
  description: string;
  enabled: boolean;
  clients: { sse: number; websocket: number };
};
export type ChannelInput = {
  name: string;
  path: string;
  description?: string;
  enabled: boolean;
};
export type RealtimeEvent = {
  id: number;
  event: string;
  data: unknown;
  ts: string;
  delivered: number;
};
export type SeqStep = { event: string; data: string; delay_ms: number };
export type EventTemplate = { name: string; label: string; data: unknown };
export type SequenceTemplate = {
  name: string;
  label: string;
  steps: { event: string; data: unknown; delay_ms: number }[];
};
export type RealtimeTemplates = {
  events: EventTemplate[];
  sequences: SequenceTemplate[];
};
export type Member = {
  user_id: string;
  email: string;
  name?: string;
  role?: string;
};
export type ImportResult = {
  created: number;
  skipped: number;
  rules: { method: string; path: string; status: number }[];
};

export type RequestLog = {
  id: string;
  method: string;
  path: string;
  query: string;
  status: number;
  request_headers: Record<string, string>;
  request_body: string;
  response_headers: Record<string, string>;
  response_body: string;
  duration_ms: number;
  rule_matched: boolean;
  logged_at: string;
};

export const projectsApi = {
  list: () => api<Project[]>("GET", "/projects"),
  create: (name: string) => api<Project>("POST", "/projects", { name }),
  update: (id: string, name: string, proxy_url = "") =>
    api<Project>("PUT", `/projects/${id}`, { name, proxy_url }),
  remove: (id: string) => api<void>("DELETE", `/projects/${id}`),
};

export const rulesApi = {
  list: (pid: string) => api<Rule[]>("GET", `/projects/${pid}/rules`),
  get: (pid: string, id: string) =>
    api<Rule>("GET", `/projects/${pid}/rules/${id}`),
  create: (pid: string, r: RuleInput) =>
    api<Rule>("POST", `/projects/${pid}/rules`, r),
  update: (pid: string, id: string, r: RuleInput) =>
    api<Rule>("PUT", `/projects/${pid}/rules/${id}`, r),
  toggle: (pid: string, id: string, enabled: boolean) =>
    api<Rule>("PATCH", `/projects/${pid}/rules/${id}`, { enabled }),
  remove: (pid: string, id: string) =>
    api<void>("DELETE", `/projects/${pid}/rules/${id}`),
};

export const channelsApi = {
  list: (pid: string) => api<Channel[]>("GET", `/projects/${pid}/channels`),
  create: (pid: string, c: ChannelInput) =>
    api<Channel>("POST", `/projects/${pid}/channels`, c),
  update: (pid: string, id: string, c: ChannelInput) =>
    api<Channel>("PUT", `/projects/${pid}/channels/${id}`, c),
  remove: (pid: string, id: string) =>
    api<void>("DELETE", `/projects/${pid}/channels/${id}`),
  send: (pid: string, id: string, event: string, data: unknown) =>
    api<RealtimeEvent>("POST", `/projects/${pid}/channels/${id}/events`, {
      event,
      data,
    }),
  sequence: (
    pid: string,
    id: string,
    steps: { event: string; data: unknown; delay_ms: number }[],
  ) =>
    api<{ steps: number }>("POST", `/projects/${pid}/channels/${id}/sequence`, {
      steps,
    }),
  events: (pid: string, id: string) =>
    api<RealtimeEvent[]>("GET", `/projects/${pid}/channels/${id}/events`),
  templates: () => api<RealtimeTemplates>("GET", "/realtime/templates"),
};

export const membersApi = {
  list: (pid: string) => api<Member[]>("GET", `/projects/${pid}/members`),
  add: (pid: string, email: string) =>
    api<Member>("POST", `/projects/${pid}/members`, { email }),
  remove: (pid: string, userId: string) =>
    api<void>("DELETE", `/projects/${pid}/members/${userId}`),
};

export const projectOpsApi = {
  importSpec: (pid: string, content: string, replace = false) =>
    api<ImportResult>("POST", `/projects/${pid}/import`, {
      format: "auto",
      content,
      replace,
    }),
  resetState: (pid: string) => api<void>("DELETE", `/projects/${pid}/state`),
};

export const logsApi = {
  list: (pid: string) =>
    api<RequestLog[]>("GET", `/projects/${pid}/logs?limit=100`),
};

/**
 * Reads the Server-Sent Events stream of a project with fetch (EventSource
 * cannot send the Authorization header). Returns a function that stops it.
 */
export function streamLogs(
  pid: string,
  onLog: (l: RequestLog) => void,
  onState: (live: boolean) => void,
) {
  const ctrl = new AbortController();
  (async () => {
    while (!ctrl.signal.aborted) {
      try {
        const res = await authFetch(`/api/projects/${pid}/logs/stream`, {
          signal: ctrl.signal,
        });
        if (!res.ok || !res.body) throw new Error(String(res.status));
        onState(true);
        const reader = res.body
          .pipeThrough(new TextDecoderStream())
          .getReader();
        let buf = "";
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          buf += value;
          let i: number;
          while ((i = buf.indexOf("\n\n")) >= 0) {
            const evt = buf.slice(0, i);
            buf = buf.slice(i + 2);
            const data = evt.split("\n").find((l) => l.startsWith("data: "));
            if (data) onLog(JSON.parse(data.slice(6)) as RequestLog);
          }
        }
      } catch {
        /* reconnect below unless aborted */
      }
      onState(false);
      await new Promise((r) => setTimeout(r, 2000));
    }
  })();
  return () => ctrl.abort();
}
