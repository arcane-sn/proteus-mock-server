package mock

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/rule"
)

// datasetRows is the decoded dataset of one rule version.
type datasetRow struct {
	m   map[string]any  // decoded, for matching and sorting
	raw json.RawMessage // as written, so output keeps key order and number formatting
}

type datasetRows struct {
	rows   []datasetRow
	fields map[string]bool
}

type datasetCacheEntry struct {
	updated time.Time
	data    *datasetRows
}

// datasetCache keeps decoded datasets so a 5 MB array is not parsed per request.
type datasetCache struct{ m sync.Map }

func (c *datasetCache) get(ru *rule.Rule) (*datasetRows, error) {
	if v, ok := c.m.Load(ru.ID); ok {
		if e := v.(datasetCacheEntry); e.updated.Equal(ru.UpdatedAt) {
			return e.data, nil
		}
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(ru.Dataset, &raws); err != nil {
		return nil, err
	}
	d := &datasetRows{rows: make([]datasetRow, len(raws)), fields: map[string]bool{}}
	for i, raw := range raws {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var m map[string]any
		if err := dec.Decode(&m); err != nil {
			return nil, err
		}
		d.rows[i] = datasetRow{m: m, raw: raw}
		for k := range m {
			d.fields[k] = true
		}
	}
	c.m.Store(ru.ID, datasetCacheEntry{updated: ru.UpdatedAt, data: d})
	return d, nil
}

// serveDataset answers a request for a dataset rule. pathParams are the :params of the rule path.
func (h *MockHandler) serveDataset(ru *rule.Rule, pathParams map[string]string, q url.Values) reply {
	data, err := h.datasets.get(ru)
	if err != nil {
		return reply{status: http.StatusInternalServerError, body: "dataset error: " + err.Error(), matched: true}
	}
	rep := reply{matched: true, delay: time.Duration(ru.DelayMs) * time.Millisecond, fault: ru.Fault}
	rep.headers = map[string]string{}
	for k, v := range ru.ResponseHeaders {
		rep.headers[k] = v
	}
	if !hasHeader(rep.headers, "Content-Type") {
		rep.headers["Content-Type"] = "application/json"
	}
	cfg := ru.DatasetConfig

	if name := lastPathParam(ru.Path); name != "" && cfg.IDField != "" {
		want := pathParams[name]
		for _, row := range data.rows {
			if v, ok := row.m[cfg.IDField]; ok && scalarString(v) == want {
				rep.status = ru.ResponseStatus
				rep.body = string(row.raw)
				return rep
			}
		}
		rep.status = http.StatusNotFound
		rep.body = `{"error":"not found"}`
		return rep
	}

	list := queryDataset(data, cfg, q)
	page, size := intParam(q, cfg.PageParam, 1), intParam(q, cfg.SizeParam, cfg.DefaultSize)
	if size > cfg.MaxSize {
		size = cfg.MaxSize
	}
	total := len(list)
	totalPages := (total + size - 1) / size
	from := min((page-1)*size, total)
	to := min(from+size, total)
	items := list[from:to]
	if items == nil {
		items = []datasetRow{}
	}

	hasNext, hasPrev := page < totalPages, page > 1

	rep.status = ru.ResponseStatus
	if cfg.Envelope == "bare" {
		rep.headers["X-Total-Count"] = strconv.Itoa(total)
		rep.headers["X-Page"] = strconv.Itoa(page)
		rep.headers["X-Page-Size"] = strconv.Itoa(size)
		rep.headers["X-Has-Next"] = strconv.FormatBool(hasNext)
		rep.headers["Access-Control-Expose-Headers"] = "X-Total-Count, X-Page, X-Page-Size, X-Has-Next"
		rep.body = mustJSON(items)
		return rep
	}
	meta := []kv{{cfg.PageKey, page}, {cfg.SizeKey, size}, {cfg.TotalKey, total}, {cfg.TotalPagesKey, totalPages},
		{cfg.HasNextKey, hasNext}, {cfg.HasPrevKey, hasPrev}}
	if cfg.PaginationKey == "" {
		rep.body = object(append([]kv{{cfg.DataKey, items}}, meta...))
	} else {
		rep.body = object([]kv{{cfg.DataKey, items}, {cfg.PaginationKey, rawJSON(object(meta))}})
	}
	return rep
}

type kv struct {
	key string
	val any
}

// rawJSON is an already encoded JSON value.
type rawJSON string

func (r rawJSON) MarshalJSON() ([]byte, error) { return []byte(r), nil }

// object encodes pairs as a JSON object, keeping their order.
func object(pairs []kv) string {
	var b strings.Builder
	b.WriteByte('{')
	for i, p := range pairs {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(mustJSON(p.key))
		b.WriteByte(':')
		b.WriteString(mustJSON(p.val))
	}
	b.WriteByte('}')
	return b.String()
}

func hasHeader(h map[string]string, name string) bool {
	for k := range h {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}

func (r datasetRow) MarshalJSON() ([]byte, error) { return r.raw, nil }

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

// lastPathParam returns the name of the last ":param" segment of a rule path.
func lastPathParam(p string) string {
	segs := strings.Split(p, "/")
	for i := len(segs) - 1; i >= 0; i-- {
		if strings.HasPrefix(segs[i], ":") {
			return segs[i][1:]
		}
	}
	return ""
}

func intParam(q url.Values, name string, def int) int {
	n, err := strconv.Atoi(q.Get(name))
	if err != nil || n < 1 {
		return def
	}
	return n
}

// queryDataset applies filters, search and sort and returns the matching rows.
func queryDataset(d *datasetRows, cfg rule.DatasetConfig, q url.Values) []datasetRow {
	type filter struct {
		field, op string
		values    []string
	}
	var filters []filter
	reserved := map[string]bool{cfg.PageParam: true, cfg.SizeParam: true, cfg.SearchParam: true, cfg.SortParam: true, cfg.SortByParam: true}
	contains := map[string]bool{}
	for _, f := range cfg.ContainsFields {
		contains[f] = true
	}
	for rawKey, vals := range q {
		if reserved[rawKey] {
			continue
		}
		key := resolveAlias(cfg.ParamAliases, rawKey)
		var values []string
		for _, v := range vals {
			for _, part := range strings.Split(v, ",") {
				values = append(values, strings.TrimSpace(part))
			}
		}
		if d.fields[key] {
			op := "eq"
			if contains[key] {
				op = "contains"
			}
			filters = append(filters, filter{key, op, values})
			continue
		}
		for _, op := range []string{"gte", "lte", "gt", "lt", "contains", "ne"} {
			if base, ok := strings.CutSuffix(key, "_"+op); ok && d.fields[base] {
				filters = append(filters, filter{base, op, values})
				break
			}
		}
	}

	search := strings.ToLower(strings.TrimSpace(q.Get(cfg.SearchParam)))
	out := make([]datasetRow, 0, len(d.rows))
rows:
	for _, row := range d.rows {
		for _, f := range filters {
			if !matchFilter(row.m[f.field], f.op, f.values) {
				continue rows
			}
		}
		if search != "" && !matchSearch(row.m, cfg.SearchFields, search) {
			continue
		}
		out = append(out, row)
	}

	sortSpec, dirDesc := q.Get(cfg.SortParam), false
	if by := q.Get(cfg.SortByParam); strings.TrimSpace(by) != "" {
		// sort_by=<fields> with sort=asc|desc; sort_by wins over "-field" in sort.
		sortSpec, dirDesc = by, strings.EqualFold(strings.TrimSpace(q.Get(cfg.SortParam)), "desc")
	}
	if sortSpec != "" {
		type key struct {
			field string
			desc  bool
		}
		var keys []key
		for _, part := range strings.Split(sortSpec, ",") {
			part = strings.TrimSpace(part)
			desc := dirDesc || strings.HasPrefix(part, "-")
			part = strings.TrimLeft(part, "+-")
			if part != "" {
				keys = append(keys, key{part, desc})
			}
		}
		sort.SliceStable(out, func(i, j int) bool {
			for _, k := range keys {
				a, aok := out[i].m[k.field]
				b, bok := out[j].m[k.field]
				aok, bok = aok && a != nil, bok && b != nil
				if !aok || !bok {
					if aok != bok {
						return aok // missing values sort last in both directions
					}
					continue
				}
				c := compareValues(a, b)
				if c == 0 {
					continue
				}
				if k.desc {
					return c > 0
				}
				return c < 0
			}
			return false
		})
	}
	return out
}

// resolveAlias rewrites a query param name through aliases, also when it
// carries an operator suffix ("statuses_ne" -> "status_ne").
func resolveAlias(aliases map[string]string, key string) string {
	if to, ok := aliases[key]; ok {
		return strings.TrimSpace(to)
	}
	for _, op := range []string{"gte", "lte", "gt", "lt", "contains", "ne"} {
		if base, ok := strings.CutSuffix(key, "_"+op); ok {
			if to, ok := aliases[base]; ok {
				return strings.TrimSpace(to) + "_" + op
			}
		}
	}
	return key
}

func matchSearch(row map[string]any, fields []string, needle string) bool {
	if len(fields) == 0 {
		for _, v := range row {
			switch v.(type) {
			case string, json.Number:
				if strings.Contains(strings.ToLower(scalarString(v)), needle) {
					return true
				}
			}
		}
		return false
	}
	for _, f := range fields {
		if v, ok := row[f]; ok && v != nil && strings.Contains(strings.ToLower(scalarString(v)), needle) {
			return true
		}
	}
	return false
}

// matchFilter reports whether value passes op against any of values
// (for ne: against none of them).
func matchFilter(value any, op string, values []string) bool {
	if value == nil {
		return op == "ne"
	}
	for _, want := range values {
		var ok bool
		switch op {
		case "eq", "ne":
			ok = compareValues(value, want) == 0
		case "contains":
			ok = strings.Contains(strings.ToLower(scalarString(value)), strings.ToLower(want))
		default:
			c := compareValues(value, want)
			ok = (op == "gt" && c > 0) || (op == "gte" && c >= 0) || (op == "lt" && c < 0) || (op == "lte" && c <= 0)
		}
		if ok {
			return op != "ne"
		}
	}
	return op == "ne"
}

// scalarString renders a JSON value as the text a user would type for it.
func scalarString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	default:
		return mustJSON(x)
	}
}

func asNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

var timeLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"}

func asTime(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	for _, l := range timeLayouts {
		if t, err := time.Parse(l, strings.TrimSpace(s)); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// compareValues orders a and b: numbers numerically, ISO dates by time,
// everything else as case-insensitive text. It returns -1, 0 or 1.
func compareValues(a, b any) int {
	if x, ok := asNumber(a); ok {
		if y, ok := asNumber(b); ok {
			switch {
			case x < y:
				return -1
			case x > y:
				return 1
			}
			return 0
		}
	}
	if x, ok := asTime(a); ok {
		if y, ok := asTime(b); ok {
			switch {
			case x.Before(y):
				return -1
			case x.After(y):
				return 1
			}
			return 0
		}
	}
	return strings.Compare(strings.ToLower(fmt.Sprint(scalarString(a))), strings.ToLower(scalarString(b)))
}
