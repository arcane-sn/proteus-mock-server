package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// validateBody ANDs all body conditions against body, in order. No conditions
// means valid. A failing condition returns ok=false with a ValidationFailure
// (not an error). An uncompilable regex returns an error wrapping
// ErrInvalidRegex; a json_path_equals condition on a body that is not valid
// JSON returns an error wrapping ErrInvalidJSONBody. Errors are never reported
// as failures.
//
// The body is parsed at most once, and only if a json_path_equals condition is
// present.
func validateBody(conds []BodyCondition, body []byte) (ok bool, failure *ValidationFailure, err error) {
	var (
		doc    any
		parsed bool
	)
	for i, c := range conds {
		var pass bool
		var reason string
		switch c.Op {
		case BodyOpContains:
			pass = bytes.Contains(body, []byte(c.Value))
			if !pass {
				reason = fmt.Sprintf("body does not contain %q", c.Value)
			}
		case BodyOpRegex:
			re, cerr := regexp.Compile(c.Value)
			if cerr != nil {
				return false, nil, fmt.Errorf("%w: body condition %d pattern %q: %v", ErrInvalidRegex, i, c.Value, cerr)
			}
			pass = re.Match(body)
			if !pass {
				reason = fmt.Sprintf("body does not match regex %q", c.Value)
			}
		case BodyOpJSONPathEquals:
			if !parsed {
				dec := json.NewDecoder(bytes.NewReader(body))
				dec.UseNumber()
				if derr := dec.Decode(&doc); derr != nil {
					return false, nil, fmt.Errorf("%w: body condition %d: %v", ErrInvalidJSONBody, i, derr)
				}
				if dec.More() {
					return false, nil, fmt.Errorf("%w: body condition %d: trailing data after JSON value", ErrInvalidJSONBody, i)
				}
				parsed = true
			}
			val, found, perr := resolveJSONPath(doc, c.Path)
			if perr != nil {
				return false, nil, fmt.Errorf("body condition %d: %w", i, perr)
			}
			switch {
			case !found:
				reason = fmt.Sprintf("json path %q not found", c.Path)
			case jsonValueString(val) != c.Value:
				reason = fmt.Sprintf("json path %q is %q, want %q", c.Path, jsonValueString(val), c.Value)
			default:
				pass = true
			}
		default:
			return false, nil, fmt.Errorf("unknown body condition op %q (condition %d)", c.Op, i)
		}
		if !pass {
			return false, &ValidationFailure{
				Index:     i,
				Condition: c,
				Reason:    fmt.Sprintf("body condition %d (%s): %s", i, c.Op, reason),
			}, nil
		}
	}
	return true, nil, nil
}

// jsonValueString renders a resolved JSON value for comparison with the
// expected string: strings as-is, numbers/bools/null in their JSON form, and
// objects/arrays as compact JSON.
func jsonValueString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case nil:
		return "null"
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	}
}

// resolveJSONPath resolves a minimal JSON path against doc. This is a small
// hand-written implementation (no third-party lib). Supported syntax:
//
//	$            the root
//	.key         object member (also a leading key without "$", e.g. "a.b[0]")
//	['key']      object member in bracket form (single or double quotes)
//	[n]          array index (non-negative)
//
// No wildcards, filters or recursive descent. found=false means the path is
// valid but does not exist in doc; a malformed path returns an error.
func resolveJSONPath(doc any, path string) (val any, found bool, err error) {
	p := strings.TrimSpace(path)
	if p == "" {
		return nil, false, fmt.Errorf("empty json path")
	}
	if p[0] == '$' {
		p = p[1:]
	} else if p[0] != '.' && p[0] != '[' {
		p = "." + p
	}
	cur := doc
	for len(p) > 0 {
		switch p[0] {
		case '.':
			end := strings.IndexAny(p[1:], ".[")
			var key string
			if end < 0 {
				key, p = p[1:], ""
			} else {
				key, p = p[1:1+end], p[1+end:]
			}
			if key == "" {
				return nil, false, fmt.Errorf("invalid json path %q: empty key", path)
			}
			obj, isObj := cur.(map[string]any)
			if !isObj {
				return nil, false, nil
			}
			next, exists := obj[key]
			if !exists {
				return nil, false, nil
			}
			cur = next
		case '[':
			end := strings.IndexByte(p, ']')
			if end < 0 {
				return nil, false, fmt.Errorf("invalid json path %q: missing ']'", path)
			}
			inner := p[1:end]
			p = p[end+1:]
			if len(inner) >= 2 && (inner[0] == '\'' || inner[0] == '"') && inner[len(inner)-1] == inner[0] {
				obj, isObj := cur.(map[string]any)
				if !isObj {
					return nil, false, nil
				}
				next, exists := obj[inner[1:len(inner)-1]]
				if !exists {
					return nil, false, nil
				}
				cur = next
				continue
			}
			idx, aerr := strconv.Atoi(inner)
			if aerr != nil || idx < 0 {
				return nil, false, fmt.Errorf("invalid json path %q: bad index %q", path, inner)
			}
			arr, isArr := cur.([]any)
			if !isArr || idx >= len(arr) {
				return nil, false, nil
			}
			cur = arr[idx]
		default:
			return nil, false, fmt.Errorf("invalid json path %q: unexpected %q", path, p[0])
		}
	}
	return cur, true, nil
}
