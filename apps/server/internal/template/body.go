package template

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// bodyResolver resolves request.body.<json.path> placeholders. The request
// body is parsed lazily on first use and only once per render.
type bodyResolver struct {
	raw    []byte
	parsed bool
	value  any
	err    error
}

func newBodyResolver(raw []byte) *bodyResolver {
	return &bodyResolver{raw: raw}
}

// resolve returns the rendered value at path. A missing key or index gives an
// empty string and no error; an empty or invalid body is an error naming the
// placeholder.
func (b *bodyResolver) resolve(seg Segment) (string, error) {
	if !b.parsed {
		b.parsed = true
		b.value, b.err = parseBody(b.raw)
	}
	if b.err != nil {
		return "", fmt.Errorf("template: %s: %w", seg.Raw, b.err)
	}
	cur := b.value
	for _, part := range strings.Split(seg.Key, ".") {
		switch v := cur.(type) {
		case map[string]any:
			next, ok := v[part]
			if !ok {
				return "", nil
			}
			cur = next
		case []any:
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= len(v) {
				return "", nil
			}
			cur = v[idx]
		default:
			return "", nil
		}
	}
	return renderValue(cur)
}

// parseBody decodes raw as a single JSON value, keeping numbers exact.
func parseBody(raw []byte) (any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("request body is empty")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("request body is not valid JSON: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("request body is not valid JSON: unexpected data after top-level value")
	}
	return v, nil
}

// renderValue renders a decoded JSON value as text: strings as is, null as
// empty, numbers, booleans, objects and arrays as compact JSON.
func renderValue(v any) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", nil
	case string:
		return t, nil
	case json.Number:
		return t.String(), nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", fmt.Errorf("template: cannot render body value: %w", err)
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
