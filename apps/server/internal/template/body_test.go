package template

import (
	"strings"
	"testing"
)

const testBody = `{
  "s": "hi",
  "n": 42,
  "f": 1.50,
  "t": true,
  "b": false,
  "z": null,
  "o": {"a": 1, "b": "x"},
  "arr": [1, "two", {"k": "v"}],
  "user": {"name": "Ann", "tags": ["a", "b"]},
  "items": [{"id": 7}, {"id": 8}]
}`

func TestRenderBody(t *testing.T) {
	tests := []struct {
		name string
		tmpl string
		want string
	}{
		{"string", "{{ request.body.s }}", "hi"},
		{"number", "{{ request.body.n }}", "42"},
		{"decimal exact", "{{ request.body.f }}", "1.50"},
		{"bool true", "{{ request.body.t }}", "true"},
		{"bool false", "{{ request.body.b }}", "false"},
		{"null", "[{{ request.body.z }}]", "[]"},
		{"object", "{{ request.body.o }}", `{"a":1,"b":"x"}`},
		{"array", "{{ request.body.arr }}", `[1,"two",{"k":"v"}]`},
		{"nested", "{{ request.body.user.name }}", "Ann"},
		{"nested array", "{{ request.body.user.tags }}", `["a","b"]`},
		{"array index", "{{ request.body.items.0.id }}", "7"},
		{"array index second", "{{ request.body.items.1.id }}", "8"},
		{"array of scalars index", "{{ request.body.arr.1 }}", "two"},
		{"no spaces", "{{request.body.s}}", "hi"},
		{"missing key", "[{{ request.body.nope }}]", "[]"},
		{"missing nested key", "[{{ request.body.user.age }}]", "[]"},
		{"index out of range", "[{{ request.body.items.5.id }}]", "[]"},
		{"non-numeric index", "[{{ request.body.items.x }}]", "[]"},
		{"negative index", "[{{ request.body.items.-1 }}]", "[]"},
		{"path through scalar", "[{{ request.body.s.x }}]", "[]"},
		{"mixed with text", "hello {{ request.body.user.name }}!", "hello Ann!"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Render(tt.tmpl, RequestData{Body: []byte(testBody)})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderBodyTopLevelValues(t *testing.T) {
	got, err := Render("{{ request.body.0 }}", RequestData{Body: []byte(`["a"]`)})
	if err != nil || got != "a" {
		t.Errorf("got %q, %v; want %q, nil", got, err, "a")
	}
}

func TestRenderBodyErrors(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantMsg string
	}{
		{"empty", "", "empty"},
		{"whitespace", "  \n", "empty"},
		{"invalid", "{not json", "not valid JSON"},
		{"trailing data", `{"a":1} x`, "not valid JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Render("{{ request.body.a }}", RequestData{Body: []byte(tt.body)})
			if err == nil {
				t.Fatal("expected error")
			}
			msg := err.Error()
			if !strings.Contains(msg, "request.body.a") || !strings.Contains(msg, tt.wantMsg) {
				t.Errorf("error %q should mention the placeholder and %q", msg, tt.wantMsg)
			}
		})
	}
}

func TestRenderBodyNotUsedIgnoresBody(t *testing.T) {
	got, err := Render("plain {{ request.params.id }}", RequestData{
		Params: map[string]string{"id": "1"},
		Body:   []byte("not json"),
	})
	if err != nil || got != "plain 1" {
		t.Errorf("got %q, %v; want %q, nil", got, err, "plain 1")
	}
}

func TestBodyResolverParsesOnce(t *testing.T) {
	b := newBodyResolver([]byte(`{"a":1,"b":2}`))
	if _, err := b.resolve(Segment{Kind: KindBody, Key: "a", Raw: "{{ request.body.a }}"}); err != nil {
		t.Fatal(err)
	}
	first := b.value
	if _, err := b.resolve(Segment{Kind: KindBody, Key: "b", Raw: "{{ request.body.b }}"}); err != nil {
		t.Fatal(err)
	}
	m1, _ := first.(map[string]any)
	m2, _ := b.value.(map[string]any)
	m1["marker"] = true
	if _, ok := m2["marker"]; !ok {
		t.Error("body was parsed more than once")
	}
}
