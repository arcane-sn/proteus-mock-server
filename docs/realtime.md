# Realtime mocks (SSE and WebSocket)

Realtime channels are for server-to-client notifications such as payment status changes. They are
separate from HTTP rules: instead of answering a request, you **push** events to whoever is connected.

1. Dashboard → **Realtime** → *New channel* (path e.g. `payments`).
2. Connect your frontend:
   - SSE: `GET /sse/<project-id>/payments` (browser `EventSource`; the SSE event name is the event name)
   - WebSocket: `ws://host/ws/<project-id>/payments`, messages are JSON `{id, event, data, ts}`
3. Push events from the console (presets: payment pending, success, failed, expired, refunded), run a
   sequence (e.g. pending, then success after 3s), or call the API:

```bash
curl -X POST "$URL/api/projects/$PID/channels/$CID/events" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"event":"payment.success","data":{"payment_id":"{{uuid}}","paid_at":"{{now}}"}}'
# {"id":1,"event":"payment.success","data":{...},"ts":"...","delivered":1}

curl -X POST "$URL/api/projects/$PID/channels/$CID/sequence" -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"steps":[{"event":"payment.pending","data":{},"delay_ms":0},{"event":"payment.success","data":{},"delay_ms":3000}]}'
```

`{{uuid}}`, `{{now}}`, `{{timestamp}}` inside string values of `data` are filled in on send.
`delivered` is how many connected clients received the event. `GET .../channels/{cid}/events` returns
the recent history (newest first). MCP tools: `list_channels`, `create_channel`, `send_event`,
`run_event_sequence`, `get_channel_events`.
