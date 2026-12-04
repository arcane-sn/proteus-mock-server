package mock

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/rule"
)

type fakeRules struct{ rules []*rule.Rule }

func (f fakeRules) ListByProject(context.Context, string, *bool) ([]*rule.Rule, error) {
	return f.rules, nil
}

func TestMockHandlerTemplates(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		headers     map[string]string
		reqBody     string
		wantStatus  int
		wantBody    string // exact, when wantErr is empty
		wantHeaders map[string]string
		wantErr     string // substring of the 500 message
	}{
		{name: "no placeholders", body: "plain text", wantStatus: 200, wantBody: "plain text"},
		{name: "param", body: "{{ request.params.id }}", wantStatus: 200, wantBody: "42"},
		{name: "query first value", body: "{{request.query.tag}}", wantStatus: 200, wantBody: "a"},
		{name: "header case-insensitive", body: "{{ request.headers.x-token }}", wantStatus: 200, wantBody: "abc"},
		{name: "body path with index", body: "{{ request.body.items.0.id }}",
			reqBody: `{"items":[{"id":7}]}`, wantStatus: 200, wantBody: "7"},
		{name: "body object compact", body: "{{ request.body.o }}",
			reqBody: `{"o": {"a": 1}}`, wantStatus: 200, wantBody: `{"a":1}`},
		{name: "body null empty", body: "[{{ request.body.n }}]",
			reqBody: `{"n":null}`, wantStatus: 200, wantBody: "[]"},
		{name: "missing keys empty", body: "[{{ request.params.x }}{{ request.query.x }}{{ request.headers.x }}]",
			wantStatus: 200, wantBody: "[]"},
		{name: "header values resolved", body: "ok",
			headers:    map[string]string{"X-Id": "{{ request.params.id }}", "X-Q": "{{ request.query.q }}"},
			wantStatus: 200, wantBody: "ok", wantHeaders: map[string]string{"X-Id": "42", "X-Q": "z"}},
		{name: "unknown placeholder body", body: "{{ foo }}", wantStatus: 500, wantErr: "foo"},
		{name: "unclosed placeholder", body: "a {{ request.params.id", wantStatus: 500, wantErr: "{{"},
		{name: "unknown placeholder in header", body: "ok",
			headers: map[string]string{"X-Bad": "{{ nope }}"}, wantStatus: 500, wantErr: "nope"},
		{name: "body placeholder empty body", body: "{{ request.body.a }}", wantStatus: 500, wantErr: "body"},
		{name: "body placeholder non-JSON", body: "{{ request.body.a }}", reqBody: "not json",
			wantStatus: 500, wantErr: "JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := fakeRules{rules: []*rule.Rule{{
				ID: "r1", Method: "POST", Path: "/users/:id", ResponseStatus: 200,
				ResponseBody: tt.body, ResponseHeaders: tt.headers, Enabled: true, CreatedAt: time.Now(),
			}}}
			r := chi.NewRouter()
			NewMockHandler(rules).Mount(r)

			req := httptest.NewRequest("POST", "/mock/p1/users/42?tag=a&tag=b&q=z", strings.NewReader(tt.reqBody))
			req.Header.Set("X-Token", "abc")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantErr != "" {
				if !strings.Contains(rec.Body.String(), tt.wantErr) {
					t.Errorf("message %q does not contain %q", rec.Body.String(), tt.wantErr)
				}
				for name := range tt.headers {
					if rec.Header().Get(name) != "" {
						t.Errorf("partial header %s sent on error", name)
					}
				}
				return
			}
			if got := rec.Body.String(); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}
			for name, want := range tt.wantHeaders {
				if got := rec.Header().Get(name); got != want {
					t.Errorf("header %s = %q, want %q", name, got, want)
				}
			}
		})
	}
}

func TestMockHandlerGenerators(t *testing.T) {
	rules := fakeRules{rules: []*rule.Rule{{
		ID: "r1", Method: "GET", Path: "/g", ResponseStatus: http.StatusOK,
		ResponseBody:    "{{ uuid }}|{{ now }}|{{ timestamp }}",
		ResponseHeaders: map[string]string{"X-Uuid": "{{uuid}}"},
		Enabled:         true, CreatedAt: time.Now(),
	}}}
	r := chi.NewRouter()
	NewMockHandler(rules).Mount(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/mock/p1/g", nil))

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	parts := strings.Split(rec.Body.String(), "|")
	if len(parts) != 3 || len(parts[0]) != 36 {
		t.Fatalf("unexpected body %q", rec.Body.String())
	}
	if _, err := time.Parse(time.RFC3339, parts[1]); err != nil {
		t.Errorf("now %q not RFC3339: %v", parts[1], err)
	}
	if len(rec.Header().Get("X-Uuid")) != 36 {
		t.Errorf("header uuid = %q", rec.Header().Get("X-Uuid"))
	}
}
