#!/usr/bin/env node
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js"
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js"
import { z } from "zod"
import { api, callMock, mockBaseUrl, serverUrl } from "./client.js"

type Project = { id: string; name: string }
type Rule = {
  id: string
  method: string
  path: string
  response_status: number
  response_headers: Record<string, string>
  response_body: string
  enabled: boolean
  [k: string]: unknown
}
type Log = {
  id: string
  method: string
  path: string
  query: string
  status: number
  request_headers: Record<string, string>
  request_body: string
  response_headers: Record<string, string>
  response_body: string
  duration_ms: number
  rule_matched: boolean
  logged_at: string
}

const server = new McpServer({ name: "proteus", version: "0.1.0" })

type ToolResult = { content: { type: "text"; text: string }[]; isError?: boolean }
const ok = (v: unknown): ToolResult => ({
  content: [{ type: "text", text: typeof v === "string" ? v : JSON.stringify(v, null, 2) }],
})

/** Wraps a handler so any failure becomes a tool error the model can read and react to. */
function tool<A>(fn: (args: A) => Promise<unknown>) {
  return async (args: A): Promise<ToolResult> => {
    try {
      return ok(await fn(args))
    } catch (e) {
      return { content: [{ type: "text", text: e instanceof Error ? e.message : String(e) }], isError: true }
    }
  }
}

const projectId = z.string().describe("Project id (from list_projects)")
const method = z.enum(["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"])

const cond = z.object({
  name: z.string(),
  op: z.enum(["equals", "contains", "exists", "regex"]),
  value: z.string().default(""),
})

const ruleFields = {
  method: method.describe("HTTP method the rule answers"),
  path: z.string().describe("Path pattern starting with /. Params use :name, e.g. /users/:id"),
  response_status: z.number().int().min(100).max(599).describe("HTTP status of the mock response"),
  response_headers: z
    .record(z.string(), z.string())
    .default({ "Content-Type": "application/json" })
    .describe("Response headers; values may contain placeholders"),
  response_body: z
    .string()
    .describe(
      "Response body. Placeholders: {{request.params.id}} {{request.query.x}} {{request.headers.x}} {{request.body.a.b}} {{uuid}} {{now}} {{timestamp}} {{seq}} {{state.key}} {{random.int.1.100}} {{random.bool}} {{random.pick.a|b|c}} {{faker.name}}",
    ),
  priority: z.number().int().default(0).describe("Higher wins when several rules match"),
  delay_ms: z.number().int().min(0).default(0).describe("Wait this long before answering"),
  fault: z
    .enum(["", "timeout", "connection_reset", "empty_response"])
    .default("")
    .describe("Simulate an upstream failure instead of the configured response"),
  response_mode: z
    .enum(["single", "sequence", "cycle", "dataset"])
    .default("single")
    .describe(
      "sequence: serve `responses` in order (last repeats); cycle: loop through them; dataset: answer list requests from `dataset` with automatic page/size, search (q), filters, sort — one rule instead of one per page",
    ),
  responses: z
    .array(z.object({
        status: z.number().int(),
        headers: z.record(z.string(), z.string()).default({}),
        body: z.string(),
        delay_ms: z.number().int().min(0).default(0),
      }))
    .default([])
    .describe("Used when response_mode is sequence or cycle"),
  query_conditions: z.array(cond).default([]).describe("Query params that must match (AND)"),
  header_conditions: z.array(cond).default([]).describe("Request headers that must match (AND)"),
  body_conditions: z
    .array(
      z.object({
        op: z.enum(["contains", "json_path_equals", "regex"]),
        path: z.string().default(""),
        value: z.string(),
      }),
    )
    .default([])
    .describe("Request body checks; a failure answers 400"),
  state_set: z.record(z.string(), z.string()).default({}).describe("key -> template saved after a match, read with {{state.key}}"),
  dataset: z
    .array(z.record(z.string(), z.unknown()))
    .default([])
    .describe(
      "Only for response_mode dataset: array of JSON objects (max 10,000 rows / 5 MB). Query params then drive the answer: ?page=2&size=20, ?q=text (search), ?<field>=value (filter, comma = OR), ?<field>_gte/_lte/_gt/_lt/_ne/_contains=…, ?sort=-field,other. If the path has a :param (e.g. /orders/:id) the single row whose id_field matches is returned. Leave response_body empty in this mode. update_rule replaces the dataset, so send it again (or use get_rule with include_dataset).",
    ),
  dataset_config: z
    .object({
      page_param: z.string().default("page"),
      size_param: z.string().default("size"),
      default_size: z.number().int().min(1).default(10),
      max_size: z.number().int().min(1).max(1000).default(100),
      search_param: z.string().default("q"),
      search_fields: z.array(z.string()).default([]).describe("Empty = all text and number fields"),
      sort_param: z.string().default("sort"),
      envelope: z
        .enum(["default", "bare"])
        .default("default")
        .describe(
          "default: {data,page,size,total,total_pages,has_next,has_prev} (nested under pagination_key when set); bare: plain array + X-Total-Count/X-Page/X-Page-Size/X-Has-Next headers",
        ),
      data_key: z.string().default("data"),
      total_key: z.string().default("total"),
      page_key: z.string().default("page"),
      size_key: z.string().default("size"),
      total_pages_key: z.string().default("total_pages"),
      id_field: z.string().default("id"),
      pagination_key: z
        .string()
        .default("")
        .describe('Empty = flat envelope. Set e.g. "pagination" to get {data, pagination:{page,size,total,total_pages,has_next,has_prev}}'),
      has_next_key: z.string().default("has_next"),
      has_prev_key: z.string().default("has_prev"),
      sort_by_param: z
        .string()
        .default("sort_by")
        .describe("With ?sort_by=<field[,field2]> the sort param holds the direction: ?sort=desc&sort_by=transaction_date (asc is the default; sort_by wins over ?sort=-field)"),
      param_aliases: z
        .record(z.string(), z.string())
        .default({})
        .describe('Rewrite incoming query param names to row fields, e.g. {"statuses":"status"} so ?statuses=paid&statuses=pending filters status (operator suffixes carry over: statuses_ne). Keys may not be page/size/search/sort/sort_by params.'),
      contains_fields: z
        .array(z.string())
        .default([])
        .describe("Fields where a plain ?field=value is a case-insensitive contains match instead of equality (e.g. transaction_id)"),
    })
    .prefault({})
    .describe("Dataset mode tuning; every field has a default"),
}

server.registerTool(
  "list_projects",
  { description: "List the Proteus projects of the configured account." },
  tool(async () => {
    const projects = await api<Project[]>("GET", "/projects")
    return projects.map((p) => ({ ...p, mock_base_url: mockBaseUrl(p.id) }))
  }),
)

server.registerTool(
  "create_project",
  { description: "Create a project. Returns its id and the base URL its mocks are served from.", inputSchema: { name: z.string().min(1) } },
  tool(async ({ name }: { name: string }) => {
    const p = await api<Project>("POST", "/projects", { name })
    return { ...p, mock_base_url: mockBaseUrl(p.id) }
  }),
)

server.registerTool(
  "delete_project",
  { description: "Delete a project and stop serving its mocks. Not undoable from the dashboard.", inputSchema: { project_id: projectId } },
  tool(async ({ project_id }: { project_id: string }) => {
    await api("DELETE", `/projects/${project_id}`)
    return "deleted"
  }),
)

server.registerTool(
  "list_rules",
  { description: "List the mock rules of a project, including disabled ones.", inputSchema: { project_id: projectId } },
  tool(async ({ project_id }: { project_id: string }) => api<Rule[]>("GET", `/projects/${project_id}/rules`)),
)

server.registerTool(
  "get_rule",
  {
    description:
      "Get one rule in full. Dataset rows are large, so only the first 5 come back as dataset_preview unless include_dataset is true.",
    inputSchema: { project_id: projectId, rule_id: z.string(), include_dataset: z.boolean().default(false) },
  },
  tool(async ({ project_id, rule_id, include_dataset }: { project_id: string; rule_id: string; include_dataset: boolean }) => {
    const { dataset, ...rule } = await api<Rule>("GET", `/projects/${project_id}/rules/${rule_id}`)
    if (include_dataset) return { ...rule, dataset }
    return Array.isArray(dataset) && dataset.length ? { ...rule, dataset_preview: dataset.slice(0, 5) } : rule
  }),
)

server.registerTool(
  "create_rule",
  {
    description:
      "Create a mock rule: requests matching method + path get the configured response. The server validates the method, path, status and placeholders. One rule per method+path: the oldest wins on a tie. For a paginated/searchable list of many rows use response_mode \"dataset\" with `dataset`.",
    inputSchema: { project_id: projectId, ...ruleFields, enabled: z.boolean().default(true) },
  },
  tool(async ({ project_id, ...rule }: { project_id: string } & Omit<Rule, "id">) =>
    api<Rule>("POST", `/projects/${project_id}/rules`, rule),
  ),
)

server.registerTool(
  "update_rule",
  {
    description: "Replace all fields of an existing rule (send the full rule, not a diff).",
    inputSchema: { project_id: projectId, rule_id: z.string(), ...ruleFields, enabled: z.boolean().default(true) },
  },
  tool(async ({ project_id, rule_id, ...rule }: { project_id: string; rule_id: string } & Omit<Rule, "id">) =>
    api<Rule>("PUT", `/projects/${project_id}/rules/${rule_id}`, rule),
  ),
)

server.registerTool(
  "set_rule_enabled",
  {
    description: "Enable or disable a rule without changing it. A disabled rule no longer answers (404).",
    inputSchema: { project_id: projectId, rule_id: z.string(), enabled: z.boolean() },
  },
  tool(async ({ project_id, rule_id, enabled }: { project_id: string; rule_id: string; enabled: boolean }) =>
    api<Rule>("PATCH", `/projects/${project_id}/rules/${rule_id}`, { enabled }),
  ),
)

server.registerTool(
  "delete_rule",
  { description: "Delete a rule.", inputSchema: { project_id: projectId, rule_id: z.string() } },
  tool(async ({ project_id, rule_id }: { project_id: string; rule_id: string }) => {
    await api("DELETE", `/projects/${project_id}/rules/${rule_id}`)
    return "deleted"
  }),
)

server.registerTool(
  "get_logs",
  {
    description:
      "Recent requests the project's mocks received, newest first, with request and response. Logs are kept 24 hours. Use it to see what a client actually sent.",
    inputSchema: { project_id: projectId, limit: z.number().int().min(1).max(100).default(20) },
  },
  tool(async ({ project_id, limit }: { project_id: string; limit: number }) =>
    api<Log[]>("GET", `/projects/${project_id}/logs?limit=${limit}`),
  ),
)

server.registerTool(
  "call_mock",
  {
    description:
      "Call a mock endpoint of a project and return the status, headers and body. Use it to check a rule works. The call also shows up in get_logs.",
    inputSchema: {
      project_id: projectId,
      method: method.default("GET"),
      path: z.string().describe("Path after the project base URL, may include a query string, e.g. /users/42?x=1"),
      headers: z.record(z.string(), z.string()).optional(),
      body: z.string().optional().describe("Raw request body, e.g. a JSON string"),
    },
  },
  tool(
    async ({ project_id, method, path, headers, body }: {
      project_id: string
      method: string
      path: string
      headers?: Record<string, string>
      body?: string
    }) => callMock(project_id, method, path, headers, body),
  ),
)

const channelId = z.string().describe("Channel id (from list_channels)")

server.registerTool(
  "list_channels",
  { description: "List the realtime (SSE + WebSocket) notification channels of a project, with connected client counts.", inputSchema: { project_id: projectId } },
  tool(async ({ project_id }: { project_id: string }) => {
    const list = await api<{ id: string; path: string }[]>("GET", `/projects/${project_id}/channels`)
    return list.map((c) => ({
      ...c,
      sse_url: `${serverUrl}/sse/${project_id}/${c.path}`,
      ws_url: `${serverUrl.replace(/^http/, "ws")}/ws/${project_id}/${c.path}`,
    }))
  }),
)

server.registerTool(
  "create_channel",
  {
    description: "Create a realtime channel. Frontends connect with EventSource at /sse/<project>/<path> or WebSocket at /ws/<project>/<path>.",
    inputSchema: { project_id: projectId, name: z.string().min(1), path: z.string().describe("Letters, digits, - _ /; no leading slash, e.g. payments"), description: z.string().default(""), enabled: z.boolean().default(true) },
  },
  tool(async ({ project_id, ...c }: { project_id: string; name: string; path: string; description: string; enabled: boolean }) =>
    api("POST", `/projects/${project_id}/channels`, c),
  ),
)

server.registerTool(
  "send_event",
  {
    description: "Push one event (e.g. payment.success) to every client connected to a channel. Returns how many clients received it.",
    inputSchema: {
      project_id: projectId,
      channel_id: channelId,
      event: z.string().describe("Event name, e.g. payment.success"),
      data: z.unknown().describe("JSON payload; {{uuid}} {{now}} {{timestamp}} placeholders are filled in"),
    },
  },
  tool(async ({ project_id, channel_id, event, data }: { project_id: string; channel_id: string; event: string; data: unknown }) =>
    api("POST", `/projects/${project_id}/channels/${channel_id}/events`, { event, data }),
  ),
)

server.registerTool(
  "run_event_sequence",
  {
    description: "Send several events in order with a delay before each, e.g. payment.pending then payment.success 3s later.",
    inputSchema: {
      project_id: projectId,
      channel_id: channelId,
      steps: z.array(z.object({ event: z.string(), data: z.unknown(), delay_ms: z.number().int().min(0).default(0) })).min(1),
    },
  },
  tool(async ({ project_id, channel_id, steps }: { project_id: string; channel_id: string; steps: unknown[] }) =>
    api("POST", `/projects/${project_id}/channels/${channel_id}/sequence`, { steps }),
  ),
)

server.registerTool(
  "get_channel_events",
  { description: "Recent events sent on a channel (newest first), with how many clients each reached.", inputSchema: { project_id: projectId, channel_id: channelId } },
  tool(async ({ project_id, channel_id }: { project_id: string; channel_id: string }) =>
    api("GET", `/projects/${project_id}/channels/${channel_id}/events`),
  ),
)

server.registerTool(
  "import_spec",
  {
    description: "Create rules from an OpenAPI 3 (JSON/YAML) or Postman collection. Returns how many rules were created and skipped.",
    inputSchema: {
      project_id: projectId,
      spec: z.string().describe("The raw spec text"),
      format: z.enum(["auto", "openapi", "postman"]).default("auto"),
      replace: z.boolean().default(false).describe("Replace existing rules with the same method+path instead of skipping them"),
    },
  },
  tool(async ({ project_id, spec, format, replace }: { project_id: string; spec: string; format: string; replace: boolean }) =>
    api("POST", `/projects/${project_id}/import`, { format, content: spec, replace }),
  ),
)

server.registerTool(
  "list_members",
  { description: "List the members of a project.", inputSchema: { project_id: projectId } },
  tool(async ({ project_id }: { project_id: string }) => api("GET", `/projects/${project_id}/members`)),
)

server.registerTool(
  "add_member",
  {
    description: "Give a registered user access to a project by email (owner only).",
    inputSchema: { project_id: projectId, email: z.string().email() },
  },
  tool(async ({ project_id, email }: { project_id: string; email: string }) =>
    api("POST", `/projects/${project_id}/members`, { email }),
  ),
)

server.registerTool(
  "remove_member",
  { description: "Remove a member from a project (owner only).", inputSchema: { project_id: projectId, user_id: z.string() } },
  tool(async ({ project_id, user_id }: { project_id: string; user_id: string }) => {
    await api("DELETE", `/projects/${project_id}/members/${user_id}`)
    return "removed"
  }),
)

server.registerTool(
  "reset_state",
  {
    description: "Clear the saved state ({{state.*}} values) and sequence counters of a project, so stateful mocks start fresh.",
    inputSchema: { project_id: projectId },
  },
  tool(async ({ project_id }: { project_id: string }) => {
    await api("DELETE", `/projects/${project_id}/state`)
    return "state reset"
  }),
)

await server.connect(new StdioServerTransport())
console.error("proteus MCP server ready")
