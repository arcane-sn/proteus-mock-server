package importer

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const maxSchemaDepth = 8

func parseOpenAPI(doc map[string]any) ([]Spec, error) {
	paths := asMap(doc["paths"])
	if paths == nil {
		return nil, fmt.Errorf("openapi document has no paths")
	}
	var out []Spec
	for _, p := range sortedKeys(paths) {
		item := asMap(resolve(doc, paths[p]))
		for _, m := range methods {
			op := asMap(resolve(doc, item[m]))
			if op == nil {
				continue
			}
			status, headers, body := buildResponse(doc, asMap(op["responses"]))
			out = append(out, Spec{Method: strings.ToUpper(m), Path: colonParams(p), Status: status, Headers: headers, Body: body})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no operations found in paths")
	}
	return out, nil
}

// resolve follows local "$ref"s ("#/a/b") up to a fixed depth.
func resolve(doc map[string]any, v any) any {
	for i := 0; i < maxSchemaDepth; i++ {
		m := asMap(v)
		ref := asStr(m["$ref"])
		if !strings.HasPrefix(ref, "#/") {
			return v
		}
		var cur any = doc
		for _, part := range strings.Split(ref[2:], "/") {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			cur = asMap(cur)[part]
		}
		v = cur
	}
	return v
}

// pickStatus returns the lowest 2xx status key, else the first numeric key, else 200.
func pickStatus(resp map[string]any) (int, string) {
	var codes []int
	for k := range resp {
		if n, err := strconv.Atoi(k); err == nil {
			codes = append(codes, n)
		}
	}
	sort.Ints(codes)
	for _, c := range codes {
		if c >= 200 && c < 300 {
			return c, strconv.Itoa(c)
		}
	}
	if len(codes) > 0 {
		return codes[0], strconv.Itoa(codes[0])
	}
	if _, ok := resp["default"]; ok {
		return 200, "default"
	}
	return 200, ""
}

func buildResponse(doc, responses map[string]any) (int, map[string]string, string) {
	status, key := pickStatus(responses)
	if key == "" {
		return status, nil, ""
	}
	resp := asMap(resolve(doc, responses[key]))
	if resp == nil {
		return status, nil, ""
	}
	// OpenAPI 3: content by media type.
	if content := asMap(resp["content"]); len(content) > 0 {
		mt := pickMediaType(content)
		media := asMap(resolve(doc, content[mt]))
		return status, contentType(mt), renderMedia(doc, mt, media["example"], asMap(media["examples"]), media["schema"])
	}
	// Swagger 2: examples by media type + schema.
	if resp["schema"] != nil || resp["examples"] != nil {
		examples := asMap(resp["examples"])
		mt := "application/json"
		if len(examples) > 0 {
			mt = pickMediaType(examples)
		}
		return status, contentType(mt), renderMedia(doc, mt, examples[mt], nil, resp["schema"])
	}
	return status, nil, ""
}

func pickMediaType(m map[string]any) string {
	keys := sortedKeys(m)
	for _, k := range keys {
		if strings.Contains(k, "json") {
			return k
		}
	}
	return keys[0]
}

func contentType(mt string) map[string]string {
	if strings.Contains(mt, "json") {
		return map[string]string{"Content-Type": "application/json"}
	}
	return map[string]string{"Content-Type": mt}
}

func renderMedia(doc map[string]any, mt string, example any, examples map[string]any, schema any) string {
	if example == nil && len(examples) > 0 {
		ex := asMap(resolve(doc, examples[sortedKeys(examples)[0]]))
		example = ex["value"]
	}
	if example == nil && schema != nil {
		example = generate(doc, schema, 0)
	}
	if example == nil {
		return ""
	}
	if s, ok := example.(string); ok && !strings.Contains(mt, "json") {
		return s
	}
	return jsonBody(example)
}

// generate builds a sample value for a schema.
func generate(doc map[string]any, schema any, depth int) any {
	if depth > maxSchemaDepth {
		return nil
	}
	s := asMap(resolve(doc, schema))
	if s == nil {
		return nil
	}
	if v, ok := s["example"]; ok {
		return v
	}
	if enum := asList(s["enum"]); len(enum) > 0 {
		return enum[0]
	}
	if v, ok := s["default"]; ok {
		return v
	}
	if all := asList(s["allOf"]); len(all) > 0 {
		merged := map[string]any{}
		for _, part := range all {
			if m, ok := generate(doc, part, depth+1).(map[string]any); ok {
				for k, v := range m {
					merged[k] = v
				}
			}
		}
		if props := asMap(s["properties"]); props != nil {
			for k, p := range props {
				merged[k] = generate(doc, p, depth+1)
			}
		}
		return merged
	}
	for _, k := range []string{"oneOf", "anyOf"} {
		if alts := asList(s[k]); len(alts) > 0 {
			return generate(doc, alts[0], depth+1)
		}
	}
	typ := asStr(s["type"])
	if typ == "" && asMap(s["properties"]) != nil {
		typ = "object"
	}
	switch typ {
	case "object":
		out := map[string]any{}
		props := asMap(s["properties"])
		for _, k := range sortedKeys(props) {
			out[k] = generate(doc, props[k], depth+1)
		}
		return out
	case "array":
		if s["items"] == nil {
			return []any{}
		}
		return []any{generate(doc, s["items"], depth+1)}
	case "integer", "number":
		return 0
	case "boolean":
		return true
	case "string":
		switch asStr(s["format"]) {
		case "uuid":
			return "{{uuid}}"
		case "date-time":
			return "{{now}}"
		case "date":
			return "2024-01-01"
		case "email":
			return "user@example.com"
		}
		return "string"
	}
	return nil
}
