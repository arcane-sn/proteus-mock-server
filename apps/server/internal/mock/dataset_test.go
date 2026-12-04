package mock

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/proteus/proteus-mock-server/apps/server/internal/rule"
)

func defaultCfg() rule.DatasetConfig {
	return rule.DatasetConfig{PageParam: "page", SizeParam: "size", DefaultSize: 10, MaxSize: 100, SearchParam: "q",
		SortParam: "sort", Envelope: "default", DataKey: "data", TotalKey: "total", PageKey: "page", SizeKey: "size",
		TotalPagesKey: "total_pages", IDField: "id", HasNextKey: "has_next", HasPrevKey: "has_prev", SortByParam: "sort_by"}
}

// 500 orders: status cycles paid/pending/failed, amount = i*10, name "Customer i", created_at by day.
func orders(n int) json.RawMessage {
	st := []string{"paid", "pending", "failed"}
	var rows []string
	for i := 1; i <= n; i++ {
		rows = append(rows, fmt.Sprintf(`{"id":%d,"name":"Customer %d","status":%q,"amount":%d,"created_at":"2026-01-%02d"}`,
			i, i, st[i%3], i*10, i%28+1))
	}
	return json.RawMessage("[" + strings.Join(rows, ",") + "]")
}

type envelope struct {
	Data       []map[string]any `json:"data"`
	Page       int              `json:"page"`
	Size       int              `json:"size"`
	Total      int              `json:"total"`
	TotalPages int              `json:"total_pages"`
}

func datasetServer(t *testing.T, path string, mutate func(*rule.Rule)) string {
	t.Helper()
	ru := rl("ds", "GET", path, "")
	ru.ResponseMode = rule.ModeDataset
	ru.Dataset = orders(500)
	ru.DatasetConfig = defaultCfg()
	if mutate != nil {
		mutate(ru)
	}
	return newServer(t, NewMockHandler(fakeRules{rules: []*rule.Rule{ru}})).URL + "/mock/p" + path
}

func getEnv(t *testing.T, url string) envelope {
	t.Helper()
	code, body := do(t, "GET", url, "", nil)
	if code != 200 {
		t.Fatalf("%s: %d %s", url, code, body)
	}
	var e envelope
	if err := json.Unmarshal([]byte(body), &e); err != nil {
		t.Fatalf("%s: %v\n%s", url, err, body)
	}
	return e
}

func TestDatasetQueries(t *testing.T) {
	base := datasetServer(t, "/orders", nil)
	firstID := func(e envelope) float64 { return e.Data[0]["id"].(float64) }
	tests := []struct {
		name              string
		query             string
		total, page, size int
		pages, rows       int
		first             float64 // id of the first row, 0 = don't check
	}{
		{"defaults", "", 500, 1, 10, 50, 10, 1},
		{"page 3 size 20", "?page=3&size=20", 500, 3, 20, 25, 20, 41},
		{"size clamped to max", "?size=5000", 500, 1, 100, 5, 100, 1},
		{"bad page and size fall back", "?page=abc&size=-4", 500, 1, 10, 50, 10, 1},
		{"page past the end is empty", "?page=99", 500, 99, 10, 50, 0, 0},
		{"last partial page", "?page=6&size=99", 500, 6, 99, 6, 5, 496},
		{"filter equals, case-insensitive", "?status=PAID", 166, 1, 10, 17, 10, 3},
		{"filter OR via comma", "?status=paid,failed&size=100", 333, 1, 100, 4, 100, 2},
		{"filter OR via repeated param", "?status=paid&status=failed", 333, 1, 10, 34, 10, 2},
		{"gte and lte on numbers", "?amount_gte=100&amount_lte=150", 6, 1, 10, 1, 6, 10},
		{"gt and lt exclusive", "?amount_gt=100&amount_lt=150", 4, 1, 10, 1, 4, 11},
		{"ne", "?status_ne=paid&status_ne=pending", 167, 1, 10, 17, 10, 2},
		{"contains", "?name_contains=customer%2049", 11, 1, 10, 2, 10, 49},
		{"date range", "?created_at_gte=2026-01-27", 34, 1, 10, 4, 10, 0},
		{"search any field", "?q=customer%20250", 1, 1, 10, 1, 1, 250},
		{"search matches numbers", "?q=4990", 1, 1, 10, 1, 1, 499},
		{"search plus filter", "?q=customer%201&status=paid", 36, 1, 10, 4, 10, 0},
		{"unknown params are ignored", "?_=123&foo=bar&page=2", 500, 2, 10, 50, 10, 11},
		{"sort desc numeric", "?sort=-amount", 500, 1, 10, 50, 10, 500},
		{"sort asc text", "?sort=name&size=3", 500, 1, 3, 167, 3, 1},
		{"multi-key sort", "?sort=status,-amount&size=1", 500, 1, 1, 500, 1, 500},
		{"no results", "?status=nope", 0, 1, 10, 0, 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := getEnv(t, base+tc.query)
			if e.Total != tc.total || e.Page != tc.page || e.Size != tc.size || e.TotalPages != tc.pages || len(e.Data) != tc.rows {
				t.Errorf("total/page/size/pages/rows = %d/%d/%d/%d/%d, want %d/%d/%d/%d/%d",
					e.Total, e.Page, e.Size, e.TotalPages, len(e.Data), tc.total, tc.page, tc.size, tc.pages, tc.rows)
			}
			if tc.first != 0 && len(e.Data) > 0 && firstID(e) != tc.first {
				t.Errorf("first id = %v, want %v", firstID(e), tc.first)
			}
		})
	}
}

func TestDatasetEmptyPageIsArrayNotNull(t *testing.T) {
	_, body := do(t, "GET", datasetServer(t, "/orders", nil)+"?page=99", "", nil)
	if !strings.HasPrefix(body, `{"data":[],`) {
		t.Errorf("body = %s", body)
	}
}

func TestDatasetNumericSortIsNotLexical(t *testing.T) {
	e := getEnv(t, datasetServer(t, "/orders", nil)+"?sort=amount&size=3")
	if e.Data[2]["amount"].(float64) != 30 { // 10, 20, 30 — lexical order would give 10, 100, 110
		t.Errorf("sort=amount: %v", e.Data)
	}
}

func TestDatasetMissingValuesSortLast(t *testing.T) {
	url := datasetServer(t, "/x", func(r *rule.Rule) {
		r.Dataset = json.RawMessage(`[{"id":1},{"id":2,"n":5},{"id":3,"n":1}]`)
	})
	for _, dir := range []string{"n", "-n"} {
		e := getEnv(t, url+"?sort="+dir)
		if e.Data[2]["id"].(float64) != 1 {
			t.Errorf("sort=%s: missing value should be last, got %v", dir, e.Data)
		}
	}
}

func TestDatasetSearchFieldsRestrictSearch(t *testing.T) {
	url := datasetServer(t, "/orders", func(r *rule.Rule) { r.DatasetConfig.SearchFields = []string{"status"} })
	if e := getEnv(t, url+"?q=customer"); e.Total != 0 {
		t.Errorf("search outside search_fields matched %d rows", e.Total)
	}
	if e := getEnv(t, url+"?q=pend"); e.Total != 167 {
		t.Errorf("search in status: total %d", e.Total)
	}
}

func TestDatasetCustomParamsAndKeys(t *testing.T) {
	url := datasetServer(t, "/orders", func(r *rule.Rule) {
		c := &r.DatasetConfig
		c.PageParam, c.SizeParam, c.SearchParam, c.SortParam = "p", "limit", "search", "order_by"
		c.DataKey, c.TotalKey, c.PageKey, c.SizeKey, c.TotalPagesKey = "items", "count", "current", "per_page", "pages"
		c.DefaultSize = 4
	})
	_, body := do(t, "GET", url+"?p=2&search=customer%201&order_by=-id", "", nil)
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"items", "count", "current", "per_page", "pages"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing key %q in %s", k, body)
		}
	}
	if string(m["current"]) != "2" || string(m["per_page"]) != "4" || string(m["count"]) != "111" {
		t.Errorf("body = %s", body)
	}
}

func TestDatasetBareEnvelope(t *testing.T) {
	url := datasetServer(t, "/orders", func(r *rule.Rule) { r.DatasetConfig.Envelope = "bare" })
	resp, err := http.Get(url + "?page=2&size=5")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var rows []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		t.Fatalf("bare body is not an array: %v", err)
	}
	if len(rows) != 5 || rows[0]["id"].(float64) != 6 {
		t.Errorf("rows = %v", rows)
	}
	for k, want := range map[string]string{"X-Total-Count": "500", "X-Page": "2", "X-Page-Size": "5"} {
		if got := resp.Header.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if resp.Header.Get("Content-Type") != "application/json" {
		t.Errorf("content-type = %q", resp.Header.Get("Content-Type"))
	}
}

func TestDatasetIDLookup(t *testing.T) {
	url := datasetServer(t, "/orders/:id", nil)
	code, body := do(t, "GET", strings.Replace(url, ":id", "42", 1), "", nil)
	if code != 200 || !strings.Contains(body, `"name":"Customer 42"`) {
		t.Errorf("found: %d %s", code, body)
	}
	code, body = do(t, "GET", strings.Replace(url, ":id", "9999", 1), "", nil)
	if code != 404 || body != `{"error":"not found"}` {
		t.Errorf("missing: %d %s", code, body)
	}
}

func TestDatasetStringIDsAndCustomIDField(t *testing.T) {
	url := datasetServer(t, "/u/:uid", func(r *rule.Rule) {
		r.Dataset = json.RawMessage(`[{"uid":"a-1","n":1},{"uid":"b-2","n":2}]`)
		r.DatasetConfig.IDField = "uid"
	})
	if _, body := do(t, "GET", strings.Replace(url, ":uid", "b-2", 1), "", nil); !strings.Contains(body, `"n":2`) {
		t.Errorf("body = %s", body)
	}
}

func TestDatasetKeepsRuleStatusHeadersAndNumbers(t *testing.T) {
	url := datasetServer(t, "/orders", func(r *rule.Rule) {
		r.ResponseStatus = 206
		r.ResponseHeaders = map[string]string{"X-Env": "mock"}
		r.Dataset = json.RawMessage(`[{"z":1,"id":1,"big":12345678901234567890,"ratio":1.50}]`)
	})
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	buf := string(raw)
	if resp.StatusCode != 206 || resp.Header.Get("X-Env") != "mock" {
		t.Errorf("status/header: %d %q", resp.StatusCode, resp.Header.Get("X-Env"))
	}
	if !strings.Contains(buf, `{"z":1,"id":1,`) {
		t.Errorf("key order changed: %s", buf)
	}
	if !strings.Contains(buf, `"big":12345678901234567890`) || !strings.Contains(buf, `"ratio":1.50`) {
		t.Errorf("numbers were rewritten: %s", buf)
	}
}

func TestDatasetCacheFollowsRuleUpdates(t *testing.T) {
	ru := rl("ds", "GET", "/x", "")
	ru.ResponseMode, ru.DatasetConfig, ru.Dataset = rule.ModeDataset, defaultCfg(), json.RawMessage(`[{"id":1}]`)
	srv := newServer(t, NewMockHandler(fakeRules{rules: []*rule.Rule{ru}}))
	if e := getEnv(t, srv.URL+"/mock/p/x"); e.Total != 1 {
		t.Fatalf("total %d", e.Total)
	}
	ru.Dataset, ru.UpdatedAt = json.RawMessage(`[{"id":1},{"id":2}]`), ru.UpdatedAt.Add(1)
	if e := getEnv(t, srv.URL+"/mock/p/x"); e.Total != 2 {
		t.Errorf("stale cache: total %d", e.Total)
	}
}

func pagination(t *testing.T, url string) (map[string]any, []any) {
	t.Helper()
	code, body := do(t, "GET", url, "", nil)
	if code != 200 {
		t.Fatalf("%s: %d %s", url, code, body)
	}
	var m struct {
		Data       []any          `json:"data"`
		Pagination map[string]any `json:"pagination"`
	}
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatal(err)
	}
	return m.Pagination, m.Data
}

func TestDatasetNestedPaginationHasNext(t *testing.T) {
	url := datasetServer(t, "/tx", func(r *rule.Rule) { r.DatasetConfig.PaginationKey = "pagination" })
	tests := []struct {
		name, query         string
		total, pages, items int
		next, prev          bool
	}{
		{"first page", "?page=1&size=10", 500, 50, 10, true, false},
		{"middle page", "?page=7&size=10", 500, 50, 10, true, true},
		{"last page", "?page=50&size=10", 500, 50, 10, false, true},
		{"past the end", "?page=51&size=10", 500, 50, 0, false, true},
		{"empty set", "?status=nope", 0, 0, 0, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, data := pagination(t, url+tc.query)
			if len(data) != tc.items || p["total"] != float64(tc.total) || p["total_pages"] != float64(tc.pages) ||
				p["has_next"] != tc.next || p["has_prev"] != tc.prev {
				t.Errorf("items=%d pagination=%v", len(data), p)
			}
		})
	}
	_, body := do(t, "GET", url+"?size=1", "", nil)
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &top); err != nil || len(top) != 2 || top["data"] == nil || top["pagination"] == nil {
		t.Errorf("want only data and pagination at the top level: %s", body)
	}
}

func TestDatasetNestedPaginationCustomKeys(t *testing.T) {
	url := datasetServer(t, "/tx", func(r *rule.Rule) {
		c := &r.DatasetConfig
		c.PaginationKey, c.HasNextKey, c.HasPrevKey, c.TotalKey = "meta", "more", "less", "count"
	})
	_, body := do(t, "GET", url+"?page=2&size=100", "", nil)
	var m struct{ Meta map[string]any }
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatal(err)
	}
	if m.Meta["more"] != true || m.Meta["less"] != true || m.Meta["count"] != float64(500) {
		t.Errorf("meta = %v", m.Meta)
	}
}

func TestDatasetFlatEnvelopeHasNextAndHeader(t *testing.T) {
	url := datasetServer(t, "/tx", nil)
	_, body := do(t, "GET", url+"?page=5&size=100", "", nil)
	if !strings.Contains(body, `"has_next":false`) || !strings.Contains(body, `"has_prev":true`) {
		t.Errorf("body tail = %s", body[len(body)-120:])
	}
	bare := datasetServer(t, "/tx", func(r *rule.Rule) { r.DatasetConfig.Envelope = "bare" })
	resp, err := http.Get(bare + "?page=1&size=100")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.Header.Get("X-Has-Next") != "true" {
		t.Errorf("X-Has-Next = %q", resp.Header.Get("X-Has-Next"))
	}
}

func TestDatasetSortByWithDirection(t *testing.T) {
	url := datasetServer(t, "/orders", nil)
	tests := []struct {
		name, query string
		first       float64
	}{
		{"desc", "?sort=desc&sort_by=amount", 500},
		{"asc", "?sort=asc&sort_by=amount", 1},
		{"direction case-insensitive", "?sort=DESC&sort_by=amount", 500},
		{"default direction is asc", "?sort_by=amount", 1},
		{"multi field, all desc", "?sort=desc&sort_by=status,amount", 499}, // pending sorts last asc, so first desc; highest amount
		{"sort_by wins over -field", "?sort=-amount&sort_by=id", 1},
		{"legacy -field still works", "?sort=-amount", 500},
		{"per-field minus flips", "?sort=asc&sort_by=status,-amount", 500}, // failed first, amount desc
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := getEnv(t, url+tc.query+"&size=1")
			if got := e.Data[0]["id"].(float64); got != tc.first {
				t.Errorf("first id = %v, want %v", got, tc.first)
			}
		})
	}
}

func TestDatasetParamAliases(t *testing.T) {
	url := datasetServer(t, "/tx", func(r *rule.Rule) {
		r.DatasetConfig.ParamAliases = map[string]string{"statuses": "status", "min_amount": "amount"}
	})
	tests := []struct {
		name, query string
		total       int
	}{
		{"alias", "?statuses=paid", 166},
		{"repeated values are OR", "?statuses=paid&statuses=pending", 333},
		{"comma values are OR", "?statuses=paid,failed", 333},
		{"operator suffix carries over", "?statuses_ne=paid", 334},
		{"alias with operator", "?min_amount_gte=4950", 6},
		{"without alias the param is ignored", "?state=paid", 500},
		{"real name still works", "?status=paid", 166},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if e := getEnv(t, url+tc.query); e.Total != tc.total {
				t.Errorf("total = %d, want %d", e.Total, tc.total)
			}
		})
	}
}

func TestDatasetContainsFields(t *testing.T) {
	url := datasetServer(t, "/tx", func(r *rule.Rule) {
		r.Dataset = json.RawMessage(`[{"id":1,"transaction_id":"TRX-ABC-001","status":"paid"},{"id":2,"transaction_id":"TRX-XYZ-002","status":"paid"},{"id":3,"transaction_id":"trx-abc-003","status":"pending"}]`)
		r.DatasetConfig.ContainsFields = []string{"transaction_id"}
	})
	if e := getEnv(t, url+"?transaction_id=abc"); e.Total != 2 {
		t.Errorf("contains match: total %d, want 2", e.Total)
	}
	if e := getEnv(t, url+"?status=pai"); e.Total != 0 {
		t.Errorf("status stays equality: total %d, want 0", e.Total)
	}
	if e := getEnv(t, url+"?transaction_id=abc&status=pending"); e.Total != 1 {
		t.Errorf("combined: total %d, want 1", e.Total)
	}
}

func TestDatasetConsumerRequest(t *testing.T) {
	// ?page=1&size=10&sort=desc&sort_by=transaction_date&statuses=paid&statuses=pending
	url := datasetServer(t, "/foral/v1/transactions", func(r *rule.Rule) {
		c := &r.DatasetConfig
		c.PaginationKey, c.ParamAliases = "pagination", map[string]string{"statuses": "status"}
		r.Dataset = json.RawMessage(`[{"id":1,"status":"paid","transaction_date":"2026-01-01"},{"id":2,"status":"failed","transaction_date":"2026-01-02"},{"id":3,"status":"pending","transaction_date":"2026-01-03"}]`)
	})
	p, data := pagination(t, url+"?page=1&size=2&sort=desc&sort_by=transaction_date&statuses=paid&statuses=pending")
	if len(data) != 2 || data[0].(map[string]any)["id"] != float64(3) || p["total"] != float64(2) || p["has_next"] != false {
		t.Errorf("data=%v pagination=%v", data, p)
	}
}
