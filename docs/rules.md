# HTTP rules

A rule answers requests to `/mock/<project-id>/<path>` that match its method and path pattern.

| Field | Meaning |
|---|---|
| `method`, `path` | `:name` segments are path params (`/users/:id`) |
| `response_status`, `response_headers`, `response_body` | The response; headers and body accept placeholders |
| `priority` | Higher wins when several rules match (ties: oldest first) |
| `query_conditions`, `header_conditions` | `{name, op, value}`, `op` = `equals`, `contains`, `exists`, `regex`; all must match |
| `body_conditions` | `{op, path, value}`, `op` = `contains`, `json_path_equals`, `regex`; failure answers 400 |
| `delay_ms` | Wait (0–60000) before answering |
| `fault` | `timeout`, `connection_reset`, `empty_response` simulate an upstream failure |
| `response_mode`, `responses` | `sequence` serves `responses` in order (last repeats), `cycle` loops; each step has `status`, `headers`, `body`, `delay_ms` |
| `response_mode: "dataset"`, `dataset`, `dataset_config` | A JSON array of objects answered with automatic paging, search, filters and sort (below) |
| `state_set` | `{key: template}` saved after a match |

## Placeholders

`{{request.params.x}}` `{{request.query.x}}` `{{request.headers.x}}` `{{request.body.a.b}}`
`{{uuid}}` `{{now}}` `{{timestamp}}` `{{seq}}` `{{state.key}}`
`{{random.int}}` `{{random.int.1.100}}` `{{random.bool}}` `{{random.pick.a|b|c}}`
`{{faker.name}}` `{{faker.email}}` `{{faker.phone}}` `{{faker.company}}`

## Dataset mode (paginated lists)

Set `response_mode` to `dataset` and put the rows in `dataset` (a JSON array of objects, max 10,000
rows / 5 MB). One rule then answers every page, search and filter. Placeholders are not rendered
inside rows. The rule's `response_status`, `response_headers`, `delay_ms` and `fault` still apply
(`Content-Type: application/json` is added when missing). Rows are returned exactly as written
(key order and number formatting are kept).

```bash
# Create it (response_body stays empty in this mode)
curl -X POST localhost:8080/api/projects/$PID/rules -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{
    "method":"GET","path":"/orders","response_status":200,"response_body":"",
    "response_mode":"dataset",
    "dataset":[{"id":1,"customer":"Ayu","status":"paid","amount":150000,"created_at":"2026-01-02"}, ...500 rows...]
  }'

M=localhost:8080/mock/$PID/orders
curl "$M?page=3&size=20"                          # paging (size is clamped to max_size)
curl "$M?q=ayu"                                    # case-insensitive search (all text/number fields)
curl "$M?status=paid,pending"                      # filter: field=value, comma or repeat = OR
curl "$M?amount_gte=100000&amount_lt=500000"       # _gte _lte _gt _lt _ne _contains
curl "$M?created_at_gte=2026-01-15&sort=-amount"   # ISO dates compare as dates; sort: -desc, comma = multi-key
```

Default answer shape:

```json
{"data":[…],"page":3,"size":20,"total":500,"total_pages":25,"has_next":true,"has_prev":true}
```

- **Filters**: any query param named like a top-level field filters on it (case-insensitive;
  numbers and ISO dates compare as numbers and dates). Params that match no field are ignored, so
  cache-busters like `?_=123` never empty the list. A page past the end returns `"data":[]` with the
  real `total`. Missing/null values sort last in both directions.
- **One row**: if the path has a `:param` (`/orders/:id`) the row whose `id_field` equals it is
  returned, or `404 {"error":"not found"}`.
- **`dataset_config`** (all optional): `page_param` `page`, `size_param` `size`, `default_size` 10,
  `max_size` 100 (max 1000), `search_param` `q`, `search_fields` (empty = all text/number fields),
  `sort_param` `sort`, `id_field` `id`, `envelope` `default` or `bare`, and the envelope key names
  `data_key` `total_key` `page_key` `size_key` `total_pages_key` `has_next_key` `has_prev_key`.
  Frontend-compat options: `pagination_key`, `sort_by_param`, `param_aliases`, `contains_fields`
  (see "Matching a frontend's query shape").
- **`envelope: "bare"`** returns a plain array and puts the numbers in `X-Total-Count`, `X-Page`
  `X-Page-Size` and `X-Has-Next` headers (exposed to browsers via CORS).
- Rule lists return `dataset_size` instead of the rows; `GET .../rules/{id}` returns the full `dataset`.
  `PUT` replaces everything, so send the dataset again when you update a rule.

### Matching a frontend's query shape

Four `dataset_config` options let one rule serve a frontend whose query and response shape differ
from the defaults:

- **`pagination_key`** (default empty = flat): nests the paging numbers, e.g. `"pagination"` →
  `{"data":[…],"pagination":{"page":1,"size":10,"total":500,"total_pages":50,"has_next":true,"has_prev":false}}`.
  Inner names follow `page_key`, `size_key`, `total_key`, `total_pages_key`, `has_next_key`,
  `has_prev_key`. Env keys must stay distinct (422 otherwise).
- **`sort_by_param`** (default `sort_by`): `?sort=desc&sort_by=transaction_date`. The `sort` param
  then only holds the direction (`asc`/`desc`, case-insensitive, default `asc`), `sort_by` takes one
  or more comma-separated fields (a `-` prefix flips that field). When `sort_by` is present it wins;
  without it `?sort=-field,other` works as before.
- **`param_aliases`**: `{"statuses":"status"}` rewrites the incoming param name to a field name
  before filtering, so repeated or comma values still mean OR and suffixes carry over
  (`statuses_ne` → `status_ne`). Alias keys cannot be the page, size, search, sort or sort_by params.
- **`contains_fields`**: `["transaction_id","order_id"]` makes a plain `?transaction_id=abc` a
  case-insensitive *contains* match for those fields; all other fields keep equality.

Worked example, `GET /foral/v1/transactions`:

```bash
curl -X POST localhost:8080/api/projects/$PID/rules -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{
    "method":"GET","path":"/foral/v1/transactions","response_status":200,"response_body":"",
    "response_mode":"dataset",
    "dataset_config":{
      "pagination_key":"pagination",
      "param_aliases":{"statuses":"status"},
      "contains_fields":["transaction_id","order_id"]
    },
    "dataset":[{"transaction_id":"TRX-001","order_id":"ORD-9","status":"paid","transaction_date":"2026-01-02"}, ...500 rows...]
  }'

curl "localhost:8080/mock/$PID/foral/v1/transactions?page=1&size=10&sort=desc&sort_by=transaction_date&statuses=paid&statuses=pending"
# {"data":[…10 rows, newest first, status paid or pending…],
#  "pagination":{"page":1,"size":10,"total":333,"total_pages":34,"has_next":true,"has_prev":false}}
```

## Stateful example

Rule 1: `POST /orders`, `state_set: {"last_order": "{{request.body.id}}"}`.
Rule 2: `GET /orders/last`, body `{"id": "{{state.last_order}}"}`.
`DELETE /api/projects/{id}/state` (dashboard: Settings → Reset state) clears state and counters.

## Proxy and import

Set a project's `proxy_url` and requests with no matching rule are forwarded there.
`POST /api/projects/{id}/import` with `{"format":"auto","content":"<spec>","replace":false}` creates
rules from an OpenAPI 3 or Postman collection; existing method+path rules are skipped unless `replace`.
