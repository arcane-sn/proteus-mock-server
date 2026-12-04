// Package template resolves {{ ... }} placeholders in mock responses. Only a
// fixed set of placeholder kinds is recognised; nothing is ever evaluated.
package template

import (
	"strconv"
	"strings"
)

// Kind classifies a placeholder.
type Kind string

const (
	KindParam     Kind = "params"
	KindQuery     Kind = "query"
	KindHeader    Kind = "headers"
	KindBody      Kind = "body"
	KindUUID      Kind = "uuid"
	KindNow       Kind = "now"
	KindTimestamp Kind = "timestamp"
	KindSeq       Kind = "seq"
	KindState     Kind = "state"
	// KindRandomInt has Key "" (any int) or "min.max" (inclusive).
	KindRandomInt  Kind = "random.int"
	KindRandomBool Kind = "random.bool"
	// KindRandomPick has Key "a|b|c".
	KindRandomPick Kind = "random.pick"
	// KindFaker has Key name, email, phone or company.
	KindFaker Kind = "faker"
)

// Segment is either literal text or a placeholder.
type Segment struct {
	// Literal is true for plain text; Text then holds the text.
	Literal bool
	Text    string

	// Placeholder fields (Literal == false).
	Kind Kind
	// Key is the param/query/header name or the JSON body path. Empty for
	// uuid, now and timestamp.
	Key string
	// Raw is the placeholder as written, including braces.
	Raw string
}

// Parse splits input into ordered literal and placeholder segments. Input
// without placeholders yields a single literal segment with the text
// unchanged (and no segments for empty input).
func Parse(input string) ([]Segment, error) {
	var segs []Segment
	rest := input
	for {
		start := strings.Index(rest, "{{")
		if start < 0 {
			if rest != "" {
				segs = append(segs, Segment{Literal: true, Text: rest})
			}
			return segs, nil
		}
		if start > 0 {
			segs = append(segs, Segment{Literal: true, Text: rest[:start]})
		}
		after := rest[start+2:]
		end := strings.Index(after, "}}")
		if end < 0 {
			return nil, &ParseError{Placeholder: rest[start:], Reason: "unclosed placeholder"}
		}
		raw := rest[start : start+2+end+2]
		expr := strings.TrimSpace(after[:end])
		kind, key, reason := classify(expr)
		if reason != "" {
			return nil, &ParseError{Placeholder: raw, Reason: reason}
		}
		segs = append(segs, Segment{Kind: kind, Key: key, Raw: raw})
		rest = after[end+2:]
	}
}

// classify maps a trimmed expression to a Kind and Key. A non-empty reason
// means the expression is empty, unknown or malformed.
func classify(expr string) (Kind, string, string) {
	switch expr {
	case "":
		return "", "", "empty placeholder"
	case "uuid":
		return KindUUID, "", ""
	case "now":
		return KindNow, "", ""
	case "timestamp":
		return KindTimestamp, "", ""
	case "seq":
		return KindSeq, "", ""
	case "random.int":
		return KindRandomInt, "", ""
	case "random.bool":
		return KindRandomBool, "", ""
	}
	if strings.HasPrefix(expr, "random.int.") {
		key := expr[len("random.int."):]
		if _, _, ok := parseIntRange(key); !ok {
			return "", "", "random.int range must look like random.int.<min>.<max> with min <= max"
		}
		return KindRandomInt, key, ""
	}
	if strings.HasPrefix(expr, "random.pick.") {
		key := expr[len("random.pick."):]
		if key == "" {
			return "", "", "missing choices in placeholder"
		}
		return KindRandomPick, key, ""
	}
	if strings.HasPrefix(expr, "faker.") {
		key := expr[len("faker."):]
		if _, ok := fakerValues[key]; !ok {
			return "", "", "unknown faker kind (use name, email, phone or company)"
		}
		return KindFaker, key, ""
	}
	if strings.HasPrefix(expr, "state.") {
		key := expr[len("state."):]
		if key == "" {
			return "", "", "missing key in placeholder"
		}
		return KindState, key, ""
	}
	prefixes := []struct {
		prefix string
		kind   Kind
	}{
		{"request.params.", KindParam},
		{"request.query.", KindQuery},
		{"request.headers.", KindHeader},
		{"request.body.", KindBody},
	}
	for _, p := range prefixes {
		if strings.HasPrefix(expr, p.prefix) {
			key := expr[len(p.prefix):]
			if key == "" {
				return "", "", "missing key in placeholder"
			}
			return p.kind, key, ""
		}
	}
	return "", "", "unknown placeholder"
}

// parseIntRange parses "min.max" (either may be negative) and requires min <= max.
func parseIntRange(key string) (int, int, bool) {
	// Split on the "." that separates two numbers: skip a leading "-".
	i := strings.Index(key[min(1, len(key)):], ".")
	if i < 0 {
		return 0, 0, false
	}
	i += min(1, len(key))
	lo, err1 := strconv.Atoi(key[:i])
	hi, err2 := strconv.Atoi(key[i+1:])
	if err1 != nil || err2 != nil || lo > hi {
		return 0, 0, false
	}
	return lo, hi, true
}
