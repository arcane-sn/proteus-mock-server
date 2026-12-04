// End-to-end smoke test: spawns the built MCP server over stdio and drives it
// against a running Proteus (PROTEUS_URL / PROTEUS_EMAIL / PROTEUS_PASSWORD).
import assert from "node:assert/strict"
import { Client } from "@modelcontextprotocol/sdk/client/index.js"
import { StdioClientTransport } from "@modelcontextprotocol/sdk/client/stdio.js"

const transport = new StdioClientTransport({
  command: "node",
  args: ["dist/index.js"],
  env: { ...process.env },
})
const client = new Client({ name: "smoke", version: "0" })
await client.connect(transport)

const call = async (name, args = {}) => {
  const r = await client.callTool({ name, arguments: args })
  const text = r.content[0].text
  return { isError: !!r.isError, text, json: r.isError ? null : safeJson(text) }
}
const safeJson = (t) => {
  try { return JSON.parse(t) } catch { return t }
}

const { tools } = await client.listTools()
console.log("tools:", tools.map((t) => t.name).join(", "))
assert.equal(tools.length, 21)

const proj = (await call("create_project", { name: "mcp-smoke" })).json
assert.ok(proj.id && proj.mock_base_url.endsWith(`/mock/${proj.id}`))

const bad = await call("create_rule", {
  project_id: proj.id, method: "GET", path: "/x", response_status: 200, response_body: "{{nope.x}}",
})
assert.ok(bad.isError && /placeholder/.test(bad.text), `bad rule should fail: ${bad.text}`)

const rule = (await call("create_rule", {
  project_id: proj.id, method: "POST", path: "/auth/login", response_status: 200,
  response_body: '{"access_token":"mock-{{uuid}}","email":"{{request.body.email}}"}',
})).json
assert.equal(rule.enabled, true)

const res = (await call("call_mock", {
  project_id: proj.id, method: "POST", path: "/auth/login",
  headers: { "Content-Type": "application/json" }, body: '{"email":"a@b.co"}',
})).json
assert.equal(res.status, 200)
assert.equal(JSON.parse(res.body).email, "a@b.co")

const logs = (await call("get_logs", { project_id: proj.id })).json
assert.equal(logs.length, 1)
assert.equal(logs[0].rule_matched, true)

await call("set_rule_enabled", { project_id: proj.id, rule_id: rule.id, enabled: false })
assert.equal((await call("call_mock", { project_id: proj.id, method: "POST", path: "/auth/login" })).json.status, 404)

// realtime: a channel accepts an event even with no client connected (delivered 0)
const ch = (await call("create_channel", { project_id: proj.id, name: "Payments", path: "/payments" })).json
const sent = await call("send_event", {
  project_id: proj.id, channel_id: ch.id, event: "payment.success", data: { payment_id: "{{uuid}}" },
})
assert.ok(!sent.isError, sent.text)
assert.equal(sent.json.delivered, 0)

await call("update_rule", {
  project_id: proj.id, rule_id: rule.id, method: "POST", path: "/auth/login",
  response_status: 201, response_body: "ok", enabled: true,
})
assert.equal((await call("call_mock", { project_id: proj.id, method: "POST", path: "/auth/login" })).json.status, 201)

// dataset mode: one rule serves every page, with search and sort
const rows = Array.from({ length: 120 }, (_, i) => ({ id: i + 1, name: `Item ${i + 1}`, price: (i + 1) * 5 }))
const ds = (await call("create_rule", {
  project_id: proj.id, method: "GET", path: "/items", response_status: 200, response_body: "",
  response_mode: "dataset", dataset: rows, dataset_config: { default_size: 20 },
})).json
assert.equal(ds.dataset_size, 120)
assert.equal(ds.dataset, undefined)
const pg = JSON.parse((await call("call_mock", { project_id: proj.id, method: "GET", path: "/items?page=3&sort=-price" })).json.body)
assert.equal(pg.total, 120)
assert.equal(pg.total_pages, 6)
assert.equal(pg.data[0].id, 120 - 40)
assert.equal(JSON.parse((await call("call_mock", { project_id: proj.id, method: "GET", path: "/items?q=item 7" })).json.body).total, 11)
const full = (await call("get_rule", { project_id: proj.id, rule_id: ds.id })).json
assert.equal(full.dataset_preview.length, 5)

assert.equal((await call("list_rules", { project_id: proj.id })).json.length, 2)
await call("delete_rule", { project_id: proj.id, rule_id: rule.id })
await call("delete_rule", { project_id: proj.id, rule_id: ds.id })
assert.equal((await call("list_rules", { project_id: proj.id })).json.length, 0)
await call("delete_project", { project_id: proj.id })
assert.ok(!(await call("list_projects")).json.some((p) => p.id === proj.id))

console.log("MCP smoke test passed")
await client.close()
