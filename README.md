# Proteus Mock Server

Self-hosted mock server. Create a project, add rules (method + path + response, with
placeholders), call `/mock/<project-id>/<path>` from your app, and watch requests live
in the dashboard.

## Quick start

```bash
# Docker
JWT_SECRET=$(openssl rand -hex 32) SIGNUP_ENABLED=true docker compose up --build
# or a single binary with the dashboard embedded
make build && JWT_SECRET=change-me ./bin/server
```

Open http://localhost:8080 and register (the first registration is always allowed).

The refresh-token cookie is `Secure`, so keep the dashboard on `localhost` or behind HTTPS.

## Features

- **HTTP mocks**: method + path rules with placeholders, conditions, priority, delay, faults,
  sequential/cycling responses, project state and paginated datasets. See [docs/rules.md](docs/rules.md).
- **Realtime mocks**: SSE and WebSocket channels you push events to from the dashboard, the API
  or MCP (payment notifications first). See [docs/realtime.md](docs/realtime.md).
- **Proxy**: requests with no matching rule are forwarded to the project's proxy URL.
- **Import**: create rules from an OpenAPI 3 (JSON/YAML) or Postman collection.
- **Members**: share a project with other registered users.
- **Live request log**, kept 24 hours; MCP tools for Claude Code.

## Mock rules

- Path params use `:name`, e.g. `/users/:id`.
- Placeholders in bodies and header values: `{{request.params.id}}`, `{{request.query.q}}`,
  `{{request.headers.x-id}}`, `{{request.body.user.id}}`, `{{uuid}}`, `{{now}}`, `{{timestamp}}`,
  `{{seq}}` (per-rule call counter), `{{state.key}}`, `{{random.int.1.100}}`, `{{random.bool}}`,
  `{{random.pick.a|b|c}}`, `{{faker.name}}` (`name`, `email`, `phone`, `company`).
- Conditions: query and header conditions (`equals`, `contains`, `exists`, `regex`) and body
  conditions (`contains`, `json_path_equals`, `regex`). A rule is skipped when a query/header
  condition fails; a failing body condition answers 400. Highest `priority` wins.
- `delay_ms` waits before answering. `fault` is `timeout`, `connection_reset` or `empty_response`.
- `response_mode` `sequence` serves `responses` in order (the last repeats); `cycle` loops.
- `response_mode` `dataset` holds a JSON array (up to 10,000 rows / 5 MB) and answers list requests
  with `?page=&size=`, `?q=` search, `?field=value` filters (+ `_gte _lte _gt _lt _ne _contains`) and
  `?sort=-field` (or `?sort=desc&sort_by=field`); with a `:id` in the path it returns one row. One rule
  instead of one per page. A nested `pagination` object with `has_next`, param aliases
  (`statuses` → `status`) and contains-match fields adapt it to an existing frontend.
  See [docs/rules.md](docs/rules.md#dataset-mode-paginated-lists).
- `state_set` saves values after a match, read back with `{{state.key}}`; "Reset state" clears them.
- Unmatched requests return 404, or go to the project's proxy URL when one is set.
  Every request is logged and kept for 24 hours.

## Realtime (SSE and WebSocket)

Create a channel in the **Realtime** tab (e.g. path `payments`), connect your frontend, then push
events from the dashboard (or `POST /api/projects/{id}/channels/{cid}/events`, or the `send_event`
MCP tool).

```js
const es = new EventSource("http://localhost:8080/sse/<project-id>/payments")
es.addEventListener("payment.success", (e) => console.log(JSON.parse(e.data)))

const ws = new WebSocket("ws://localhost:8080/ws/<project-id>/payments")
ws.onmessage = (m) => console.log(JSON.parse(m.data)) // {id, event, data, ts}
```

```bash
curl -N http://localhost:8080/sse/<project-id>/payments
curl -X POST http://localhost:8080/api/projects/<project-id>/channels/<channel-id>/events \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"event":"payment.success","data":{"payment_id":"{{uuid}}","status":"success"}}'
```

## HTTP API

| Route | Auth |
|---|---|
| `POST /auth/register`, `/auth/login`, `/auth/refresh`, `/auth/logout` | no |
| `GET/POST /api/projects`, `GET/PUT/DELETE /api/projects/{id}` (PUT accepts `proxy_url`) | Bearer |
| `GET/POST /api/projects/{id}/rules`, `GET/PUT/PATCH/DELETE .../rules/{ruleID}` | Bearer |
| `GET/DELETE /api/projects/{id}/state` (saved state, counters / reset) | Bearer |
| `POST /api/projects/{id}/import` (`{format, content, replace}`) | Bearer |
| `GET/POST /api/projects/{id}/members`, `DELETE .../members/{userID}` | Bearer |
| `GET/POST /api/projects/{id}/channels`, `GET/PUT/DELETE .../channels/{cid}` | Bearer |
| `POST .../channels/{cid}/events`, `GET .../channels/{cid}/events`, `POST .../channels/{cid}/sequence` | Bearer |
| `GET /api/realtime/templates` | Bearer |
| `GET /api/projects/{id}/logs`, `GET .../logs/stream` (SSE) | Bearer |
| `ANY /mock/{projectID}/*` | no |
| `GET /sse/{projectID}/{channel}`, `GET /ws/{projectID}/{channel}` | no |

## MCP server (Claude Code)

`apps/mcp` exposes the admin API as MCP tools (projects, rules, logs, `call_mock`, realtime channels and `send_event`, import, members, `reset_state`) so an
assistant can set up and check mocks. Build it and register it once:

```bash
make mcp
claude mcp add proteus \
  --env PROTEUS_URL=http://localhost:8080 \
  --env PROTEUS_EMAIL=<email> --env PROTEUS_PASSWORD=<password> \
  -- node $(pwd)/apps/mcp/dist/index.js
```

It logs in with that account itself and renews the token when it expires.
`PROTEUS_URL=... PROTEUS_EMAIL=... PROTEUS_PASSWORD=... node apps/mcp/test/smoke.mjs` runs an
end-to-end check against a running server.

## Development

`make test` runs the Go tests (including an end-to-end test). For the dashboard run the
server on :8080 and `make dev-dashboard` (Vite proxies the API); `make dashboard` builds it
into the Go binary.

## Environment variables

| Variable            | Required | Default             | Description                                                |
|---------------------|----------|---------------------|------------------------------------------------------------|
| `JWT_SECRET`        | yes      | -                   | Secret for signing JWTs                                    |
| `PORT`              | no       | `8080`              | HTTP port (1-65535)                                        |
| `DB_PATH`           | no       | `./data/proteus.db` | SQLite database path                                       |
| `SIGNUP_ENABLED`    | no       | `false`             | `true` or `false`; the first registration is always allowed |
| `ACCESS_TOKEN_TTL`  | no       | `15m`               | Access JWT lifetime (e.g. `15m`, `1h`)                     |
| `REFRESH_TOKEN_TTL` | no       | `7d`                | Refresh token lifetime (e.g. `24h`, `7d`)                  |

The server exits with an error and a non-zero code if `JWT_SECRET` is missing or a value is invalid.

## Make targets

- `make build`: builds the binary to `bin/server`.
- `make run`: runs the server; env vars are passed from the shell, e.g. `JWT_SECRET=x make run`.
- `make test`: runs all Go tests in `apps/server`.

Check that the server is up: `curl localhost:8080/healthz` returns `200` with body `ok`.
