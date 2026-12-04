package importer

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	postmanVar   = regexp.MustCompile(`\{\{\s*([^}\s]+)\s*\}\}`)
	postmanHost  = regexp.MustCompile(`^(?:[a-zA-Z][a-zA-Z0-9+.-]*://)?(?:\{\{[^}]*\}\}|[^/{]+)`)
	skipRespHdrs = map[string]bool{"content-length": true, "transfer-encoding": true, "connection": true, "content-encoding": true}
)

func parsePostman(doc map[string]any) ([]Spec, error) {
	var out []Spec
	walkPostman(asList(doc["item"]), &out)
	if len(out) == 0 {
		return nil, fmt.Errorf("no requests found in collection")
	}
	return out, nil
}

func walkPostman(items []any, out *[]Spec) {
	for _, it := range items {
		item := asMap(it)
		if sub := asList(item["item"]); sub != nil {
			walkPostman(sub, out)
			continue
		}
		req := asMap(item["request"])
		if req == nil {
			continue
		}
		method := strings.ToUpper(asStr(req["method"]))
		if method == "" {
			method = "GET"
		}
		if !contains(methods, strings.ToLower(method)) {
			continue
		}
		spec := Spec{Method: method, Path: postmanPath(req["url"]), Status: 200}
		if resps := asList(item["response"]); len(resps) > 0 {
			r := asMap(resps[0])
			if code, ok := r["code"].(int); ok && code >= 100 && code <= 599 {
				spec.Status = code
			}
			spec.Body = asStr(r["body"])
			for _, h := range asList(r["header"]) {
				hm := asMap(h)
				k, v := asStr(hm["key"]), asStr(hm["value"])
				if k == "" || skipRespHdrs[strings.ToLower(k)] {
					continue
				}
				if spec.Headers == nil {
					spec.Headers = map[string]string{}
				}
				spec.Headers[k] = v
			}
		}
		*out = append(*out, spec)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// postmanPath builds a rule path from a Postman url (string or object).
func postmanPath(u any) string {
	var segs []string
	switch t := u.(type) {
	case string:
		segs = splitRawURL(t)
	case map[string]any:
		if parts := asList(t["path"]); len(parts) > 0 {
			for _, p := range parts {
				segs = append(segs, asStr(p))
			}
		} else {
			segs = splitRawURL(asStr(t["raw"]))
		}
	}
	var clean []string
	for _, s := range segs {
		s = postmanVar.ReplaceAllString(s, ":$1")
		s = colonParams(s)
		if s != "" {
			clean = append(clean, s)
		}
	}
	return "/" + strings.Join(clean, "/")
}

func splitRawURL(raw string) []string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	raw = postmanHost.ReplaceAllString(raw, "")
	return strings.Split(raw, "/")
}
