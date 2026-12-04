package template

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func lit(s string) Segment { return Segment{Literal: true, Text: s} }

func ph(raw string, k Kind, key string) Segment { return Segment{Kind: k, Key: key, Raw: raw} }

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []Segment
	}{
		{"empty input", "", nil},
		{"plain text", "hello world", []Segment{lit("hello world")}},
		{"stray closing braces", "a }} b", []Segment{lit("a }} b")}},
		{"no spaces", "{{uuid}}", []Segment{ph("{{uuid}}", KindUUID, "")}},
		{"spaces", "{{ uuid }}", []Segment{ph("{{ uuid }}", KindUUID, "")}},
		{"tabs and many spaces", "{{\t  now \n}}", []Segment{ph("{{\t  now \n}}", KindNow, "")}},
		{"timestamp", "{{ timestamp }}", []Segment{ph("{{ timestamp }}", KindTimestamp, "")}},
		{"param", "{{request.params.id}}", []Segment{ph("{{request.params.id}}", KindParam, "id")}},
		{"query", "{{ request.query.page }}", []Segment{ph("{{ request.query.page }}", KindQuery, "page")}},
		{"header", "{{ request.headers.X-Token }}", []Segment{ph("{{ request.headers.X-Token }}", KindHeader, "X-Token")}},
		{"body path", "{{ request.body.items.0.id }}", []Segment{ph("{{ request.body.items.0.id }}", KindBody, "items.0.id")}},
		{
			"multiple with text",
			"id={{ request.params.id }}, at {{now}}!",
			[]Segment{
				lit("id="),
				ph("{{ request.params.id }}", KindParam, "id"),
				lit(", at "),
				ph("{{now}}", KindNow, ""),
				lit("!"),
			},
		},
		{
			"adjacent placeholders",
			"{{uuid}}{{ now }}",
			[]Segment{ph("{{uuid}}", KindUUID, ""), ph("{{ now }}", KindNow, "")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestParseWhitespaceEquivalence(t *testing.T) {
	a, err := Parse("{{request.query.x}}")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Parse("{{ request.query.x }}")
	if err != nil {
		t.Fatal(err)
	}
	if a[0].Kind != b[0].Kind || a[0].Key != b[0].Key {
		t.Errorf("kind/key differ: %#v vs %#v", a[0], b[0])
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		placeholder string
		reason      string
	}{
		{"unknown", "x {{ foo }} y", "{{ foo }}", "unknown placeholder"},
		{"unknown request area", "{{ request.cookies.a }}", "{{ request.cookies.a }}", "unknown placeholder"},
		{"code-like expression", "{{ 1+1 }}", "{{ 1+1 }}", "unknown placeholder"},
		{"bare request", "{{ request }}", "{{ request }}", "unknown placeholder"},
		{"unclosed", "hello {{ uuid", "{{ uuid", "unclosed placeholder"},
		{"unclosed only opening", "{{", "{{", "unclosed placeholder"},
		{"unclosed after valid", "{{uuid}} and {{ now", "{{ now", "unclosed placeholder"},
		{"empty", "{{}}", "{{}}", "empty placeholder"},
		{"empty with spaces", "a {{   }} b", "{{   }}", "empty placeholder"},
		{"missing param key", "{{ request.params. }}", "{{ request.params. }}", "missing key in placeholder"},
		{"missing body path", "{{request.body.}}", "{{request.body.}}", "missing key in placeholder"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)
			if err == nil {
				t.Fatalf("expected error, got segments %#v", got)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("error %T is not *ParseError", err)
			}
			if pe.Placeholder != tt.placeholder {
				t.Errorf("placeholder = %q, want %q", pe.Placeholder, tt.placeholder)
			}
			if pe.Reason != tt.reason {
				t.Errorf("reason = %q, want %q", pe.Reason, tt.reason)
			}
			if !strings.Contains(err.Error(), tt.placeholder) {
				t.Errorf("message %q does not name placeholder %q", err.Error(), tt.placeholder)
			}
		})
	}
}
