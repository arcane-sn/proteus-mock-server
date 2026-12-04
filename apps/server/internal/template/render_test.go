package template

import (
	"errors"
	"testing"
)

func TestRender(t *testing.T) {
	data := RequestData{
		Params:  map[string]string{"id": "42"},
		Query:   map[string][]string{"tag": {"a", "b"}, "q": {"x"}},
		Headers: map[string][]string{"X-Token": {"abc"}, "content-type": {"text/plain", "other"}},
	}
	tests := []struct {
		name string
		tmpl string
		want string
	}{
		{"no placeholders", "plain text", "plain text"},
		{"param", "id={{ request.params.id }}", "id=42"},
		{"param no spaces", "{{request.params.id}}", "42"},
		{"query", "{{ request.query.q }}", "x"},
		{"repeated query first value", "{{ request.query.tag }}", "a"},
		{"header", "{{ request.headers.X-Token }}", "abc"},
		{"header lowercase lookup", "{{ request.headers.x-token }}", "abc"},
		{"header uppercase lookup", "{{ request.headers.X-TOKEN }}", "abc"},
		{"header stored lowercase", "{{ request.headers.Content-Type }}", "text/plain"},
		{"missing param", "[{{ request.params.nope }}]", "[]"},
		{"missing query", "[{{ request.query.nope }}]", "[]"},
		{"missing header", "[{{ request.headers.nope }}]", "[]"},
		{"mixed", "{{ request.params.id }}-{{ request.query.q }}", "42-x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Render(tt.tmpl, data)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderNilData(t *testing.T) {
	got, err := Render("{{ request.params.a }}{{ request.query.b }}{{ request.headers.c }}", RequestData{})
	if err != nil || got != "" {
		t.Errorf("got %q, %v; want empty string, nil", got, err)
	}
}

func TestRenderParseError(t *testing.T) {
	for _, tmpl := range []string{"{{ foo }}", "{{ request.params.id"} {
		_, err := Render(tmpl, RequestData{})
		var pe *ParseError
		if !errors.As(err, &pe) {
			t.Errorf("Render(%q) error = %v, want *ParseError", tmpl, err)
		}
	}
}
