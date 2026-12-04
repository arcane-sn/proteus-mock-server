// Package importer turns an OpenAPI/Swagger document or a Postman collection
// into mock rule specs, and serves the import route.
package importer

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Spec is one rule to create. Body may contain {{placeholders}}.
type Spec struct {
	Method  string
	Path    string
	Status  int
	Headers map[string]string
	Body    string
}

// Parse detects (format "auto") or applies format ("openapi" or "postman") and
// returns the specs in a stable order.
func Parse(format, content string) ([]Spec, error) {
	doc, err := decode(content)
	if err != nil {
		return nil, err
	}
	m, _ := doc.(map[string]any)
	if m == nil {
		return nil, errors.New("document must be a JSON or YAML object")
	}
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "auto":
		if _, ok := m["paths"]; ok {
			return parseOpenAPI(m)
		}
		if _, ok := m["item"]; ok {
			return parsePostman(m)
		}
		return nil, errors.New("unrecognised document: expected OpenAPI/Swagger (paths) or Postman collection (item)")
	case "openapi":
		return parseOpenAPI(m)
	case "postman":
		return parsePostman(m)
	}
	return nil, fmt.Errorf("unknown format %q (use openapi, postman or auto)", format)
}

// decode parses JSON or YAML (JSON is valid YAML) and normalises map keys to strings.
func decode(content string) (any, error) {
	var v any
	if err := yaml.Unmarshal([]byte(content), &v); err != nil {
		return nil, fmt.Errorf("cannot parse document: %w", err)
	}
	return normalize(v), nil
}

func normalize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = normalize(x)
		}
		return t
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[fmt.Sprint(k)] = normalize(x)
		}
		return out
	case []any:
		for i, x := range t {
			t[i] = normalize(x)
		}
		return t
	}
	return v
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func asList(v any) []any         { l, _ := v.([]any); return l }
func asStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

var methods = []string{"get", "post", "put", "patch", "delete", "head", "options"}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// colonParams rewrites {name} to :name.
func colonParams(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		if p[i] == '{' {
			if j := strings.IndexByte(p[i:], '}'); j > 0 {
				b.WriteByte(':')
				b.WriteString(strings.Trim(p[i+1:i+j], "{} "))
				i += j
				continue
			}
		}
		b.WriteByte(p[i])
	}
	return b.String()
}

func jsonBody(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}

func decodeLimited(w http.ResponseWriter, r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, maxImportBytes)).Decode(v)
}
