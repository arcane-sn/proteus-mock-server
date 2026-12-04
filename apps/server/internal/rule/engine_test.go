package rule

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
)

func TestEngineFieldsRoundTrip(t *testing.T) {
	ctx := context.Background()
	_, repo, u, p := setup(t)
	r := &Rule{ProjectID: p.ID, Method: "POST", Path: "/pay", ResponseStatus: 200, Enabled: true,
		Priority: 3, DelayMs: 250, Fault: FaultTimeout, ResponseMode: ModeCycle,
		QueryConditions:  []Condition{{Name: "q", Op: "equals", Value: "1"}},
		HeaderConditions: []Condition{{Name: "X", Op: "exists"}},
		BodyConditions:   []BodyCondition{{Op: "json_path_equals", Path: "a.b", Value: "c"}},
		Responses:        []Response{{Status: 201, Headers: map[string]string{"A": "b"}, Body: "x", DelayMs: 5}},
		StateSet:         map[string]string{"k": "{{uuid}}"}}
	if err := repo.Create(ctx, u.ID, r); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name      string
		got, want any
	}{
		{"priority", got.Priority, 3}, {"delay", got.DelayMs, 250}, {"fault", got.Fault, FaultTimeout},
		{"mode", got.ResponseMode, ModeCycle}, {"query", got.QueryConditions, r.QueryConditions},
		{"header", got.HeaderConditions, r.HeaderConditions}, {"body", got.BodyConditions, r.BodyConditions},
		{"responses", got.Responses, r.Responses}, {"state", got.StateSet, r.StateSet},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %#v, want %#v", c.name, c.got, c.want)
		}
	}
}

type owner struct{}

func (owner) Owns(context.Context, string, string) (bool, error) { return true, nil }

func TestRuleHandlerValidationAndState(t *testing.T) {
	_, repo, u, p := setup(t)
	rt := NewRuntime()
	h := NewRuleHandler(owner{}, repo).WithRuntime(rt)
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.ContextWithIdentity(r.Context(), auth.Identity{UserID: u.ID})))
		})
	})
	h.Mount(router)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}
	base := func(extra string) string {
		return `{"method":"GET","path":"/a","response_status":200,"response_body":"ok"` + extra + `}`
	}
	bad := map[string]string{
		"bad op":          `,"query_conditions":[{"name":"q","op":"nope"}]`,
		"bad regex":       `,"header_conditions":[{"name":"q","op":"regex","value":"("}]`,
		"body no path":    `,"body_conditions":[{"op":"json_path_equals","value":"x"}]`,
		"delay too big":   `,"delay_ms":60001`,
		"bad fault":       `,"fault":"boom"`,
		"bad mode":        `,"response_mode":"random"`,
		"empty sequence":  `,"response_mode":"sequence"`,
		"bad step status": `,"response_mode":"cycle","responses":[{"status":99}]`,
		"bad state key":   `,"state_set":{"a b":"x"}`,
		"bad state tmpl":  `,"state_set":{"a":"{{nope}}"}`,
	}
	for name, extra := range bad {
		if rec := call("POST", "/projects/"+p.ID+"/rules", base(extra)); rec.Code != 422 {
			t.Errorf("%s: status %d, want 422 (%s)", name, rec.Code, rec.Body.String())
		}
	}

	rec := call("POST", "/projects/"+p.ID+"/rules", base(`,"priority":2,"fault":"empty_response","state_set":{"id":"{{uuid}}"}`))
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var got ruleResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Priority != 2 || got.ResponseMode != "single" || got.StateSet["id"] != "{{uuid}}" || got.QueryConditions == nil {
		t.Errorf("response = %+v", got)
	}

	rt.SetState(p.ID, map[string]string{"k": "v"})
	rt.Hit(p.ID, "r1")
	rec = call("GET", "/projects/"+p.ID+"/state", "")
	if !strings.Contains(rec.Body.String(), `"k":"v"`) || !strings.Contains(rec.Body.String(), `"r1":1`) {
		t.Errorf("state dump: %s", rec.Body.String())
	}
	if rec = call("DELETE", "/projects/"+p.ID+"/state", ""); rec.Code != 204 || len(rt.State(p.ID)) != 0 || len(rt.Hits(p.ID)) != 0 {
		t.Errorf("reset: %d state=%v hits=%v", rec.Code, rt.State(p.ID), rt.Hits(p.ID))
	}
}
