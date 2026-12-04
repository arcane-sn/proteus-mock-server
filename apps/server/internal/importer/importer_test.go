package importer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
	"github.com/proteus/proteus-mock-server/apps/server/internal/project"
	"github.com/proteus/proteus-mock-server/apps/server/internal/rule"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

const openapiYAML = `
openapi: 3.0.0
paths:
  /users/{id}:
    get:
      responses:
        "404": {description: nope}
        "200":
          content:
            application/json:
              schema: {$ref: '#/components/schemas/User'}
    delete:
      responses:
        "204": {description: gone}
  /pay:
    post:
      responses:
        "201":
          content:
            application/json:
              examples:
                ok: {value: {status: paid}}
components:
  schemas:
    User:
      type: object
      properties:
        id: {type: string, format: uuid}
        created: {type: string, format: date-time}
        role: {type: string, enum: [admin, user]}
        tags: {type: array, items: {type: string}}
        age: {type: integer}
`

func find(t *testing.T, specs []Spec, method, path string) Spec {
	t.Helper()
	for _, s := range specs {
		if s.Method == method && s.Path == path {
			return s
		}
	}
	t.Fatalf("no spec %s %s in %+v", method, path, specs)
	return Spec{}
}

func TestParseOpenAPIYAML(t *testing.T) {
	specs, err := Parse("auto", openapiYAML)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 3 {
		t.Fatalf("got %d specs", len(specs))
	}
	get := find(t, specs, "GET", "/users/:id")
	if get.Status != 200 || get.Headers["Content-Type"] != "application/json" {
		t.Fatalf("get = %+v", get)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(get.Body), &body); err != nil {
		t.Fatalf("body %q: %v", get.Body, err)
	}
	if body["id"] != "{{uuid}}" || body["created"] != "{{now}}" || body["role"] != "admin" || body["age"] != float64(0) {
		t.Fatalf("body = %v", body)
	}
	if find(t, specs, "DELETE", "/users/:id").Status != 204 {
		t.Fatal("delete status")
	}
	pay := find(t, specs, "POST", "/pay")
	if pay.Status != 201 || !strings.Contains(pay.Body, `"paid"`) {
		t.Fatalf("pay = %+v", pay)
	}
}

func TestParseSwagger2JSON(t *testing.T) {
	doc := `{"swagger":"2.0","paths":{"/a/{x}":{"get":{"responses":{"200":{"schema":{"type":"object","properties":{"n":{"type":"integer","example":7}}}}}}}}}`
	specs, err := Parse("openapi", doc)
	if err != nil || len(specs) != 1 {
		t.Fatalf("%v %v", specs, err)
	}
	if specs[0].Path != "/a/:x" || !strings.Contains(specs[0].Body, `"n": 7`) {
		t.Fatalf("spec = %+v", specs[0])
	}
}

func TestParsePostman(t *testing.T) {
	doc := `{"info":{},"item":[{"name":"folder","item":[
	 {"request":{"method":"GET","url":{"raw":"{{baseUrl}}/users/:id?x=1","path":["users",":id"]}},
	  "response":[{"code":200,"header":[{"key":"Content-Type","value":"application/json"},{"key":"Content-Length","value":"2"}],"body":"{\"a\":1}"}]},
	 {"request":{"method":"POST","url":"{{baseUrl}}/orders/{{orderId}}"}}]}]}`
	specs, err := Parse("auto", doc)
	if err != nil || len(specs) != 2 {
		t.Fatalf("%v %v", specs, err)
	}
	g := find(t, specs, "GET", "/users/:id")
	if g.Body != `{"a":1}` || g.Headers["Content-Type"] != "application/json" || len(g.Headers) != 1 {
		t.Fatalf("get = %+v", g)
	}
	p := find(t, specs, "POST", "/orders/:orderId")
	if p.Status != 200 || p.Body != "" {
		t.Fatalf("post = %+v", p)
	}
}

func TestParseErrors(t *testing.T) {
	for _, c := range []struct{ format, content string }{
		{"auto", "{not json: ["}, {"auto", `{"foo":1}`}, {"nope", `{}`}, {"openapi", `{"paths":{}}`}, {"auto", "- a\n- b"},
	} {
		if _, err := Parse(c.format, c.content); err == nil {
			t.Fatalf("Parse(%q, %q) = nil error", c.format, c.content)
		}
	}
}

func TestImportRoute(t *testing.T) {
	db := store.OpenTest(t)
	ctx := context.Background()
	u := &auth.User{Email: "a@example.com", Name: "A", PasswordHash: "h"}
	if err := auth.NewUserRepository(db).Create(ctx, "", u); err != nil {
		t.Fatal(err)
	}
	other := &auth.User{Email: "b@example.com", Name: "B", PasswordHash: "h"}
	if err := auth.NewUserRepository(db).Create(ctx, "", other); err != nil {
		t.Fatal(err)
	}
	projects := project.NewProjectRepository(db)
	p := &project.Project{OwnerID: u.ID, Name: "p"}
	if err := projects.Create(ctx, u.ID, p); err != nil {
		t.Fatal(err)
	}
	rules := rule.NewRuleRepository(db)
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(auth.Authenticate("test-secret-test-secret-test-secret"))
		NewHandler(projects, rules).Mount(r)
	})
	post := func(uid string, body map[string]any) (int, importResponse) {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/projects/"+p.ID+"/import", strings.NewReader(string(b)))
		tok, _ := auth.IssueAccessJWT([]byte("test-secret-test-secret-test-secret"), uid, auth.RoleUser, time.Minute, time.Now())
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var resp importResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return rec.Code, resp
	}

	if code, _ := post(other.ID, map[string]any{"content": openapiYAML}); code != http.StatusNotFound {
		t.Fatalf("stranger = %d", code)
	}
	if code, _ := post(u.ID, map[string]any{"content": "{bad: ["}); code != http.StatusUnprocessableEntity {
		t.Fatalf("bad = %d", code)
	}
	code, resp := post(u.ID, map[string]any{"format": "auto", "content": openapiYAML})
	if code != 200 || resp.Created != 3 || resp.Skipped != 0 {
		t.Fatalf("first import = %d %+v", code, resp)
	}
	_, resp = post(u.ID, map[string]any{"content": openapiYAML})
	if resp.Created != 0 || resp.Skipped != 3 {
		t.Fatalf("second import = %+v", resp)
	}
	_, resp = post(u.ID, map[string]any{"content": openapiYAML, "replace": true})
	if resp.Created != 3 {
		t.Fatalf("replace import = %+v", resp)
	}
	list, _ := rules.ListByProject(ctx, p.ID, nil)
	if len(list) != 3 {
		t.Fatalf("rules after replace = %d, want 3", len(list))
	}
}
