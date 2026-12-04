package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/config"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

type client struct {
	t     *testing.T
	base  string
	token string
}

func (c *client) do(method, path, body string) (int, []byte) {
	c.t.Helper()
	req, err := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func (c *client) json(method, path, body string, want int, out any) {
	c.t.Helper()
	code, b := c.do(method, path, body)
	if code != want {
		c.t.Fatalf("%s %s = %d, want %d: %s", method, path, code, want, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			c.t.Fatalf("decode %s: %v", b, err)
		}
	}
}

// TestEndToEnd registers a user, creates a project and a rule, calls the mock
// and reads the request back from the logs (list and live stream).
func TestEndToEnd(t *testing.T) {
	db := store.OpenTest(t)
	h, _ := newRouter(config.Config{
		JWTSecret: "test-secret", SignupEnabled: true,
		AccessTokenTTL: time.Minute, RefreshTokenTTL: time.Hour,
	}, db)
	srv := httptest.NewServer(h)
	defer srv.Close()
	c := &client{t: t, base: srv.URL}

	c.json("POST", "/auth/register", `{"email":"a@b.co","password":"correct horse battery","name":"A"}`, http.StatusCreated, nil)
	var login struct {
		AccessToken string `json:"access_token"`
	}
	c.json("POST", "/auth/login", `{"email":"a@b.co","password":"correct horse battery"}`, http.StatusOK, &login)
	c.token = login.AccessToken

	if code, _ := (&client{t: t, base: srv.URL}).do("GET", "/api/projects", ""); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/projects = %d, want 401", code)
	}

	var proj struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/projects", `{"name":"demo"}`, http.StatusCreated, &proj)

	c.json("POST", "/api/projects/"+proj.ID+"/rules",
		`{"method":"get","path":"/users/:id","response_status":200,"response_headers":{"Content-Type":"application/json"},"response_body":"{\"id\":\"{{nope.id}}\"}"}`,
		http.StatusUnprocessableEntity, nil) // sanity: bad placeholder syntax is checked below
	var ru struct {
		ID string `json:"id"`
	}
	c.json("POST", "/api/projects/"+proj.ID+"/rules",
		`{"method":"get","path":"/users/:id","response_status":200,"response_headers":{"Content-Type":"application/json"},"response_body":"{\"id\":\"{{request.params.id}}\"}"}`,
		http.StatusCreated, &ru)

	// Open the live stream before the mock call.
	req, _ := http.NewRequest("GET", srv.URL+"/api/projects/"+proj.ID+"/logs/stream", nil)
	req.Header.Set("Authorization", "Bearer "+c.token)
	sres, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer sres.Body.Close()
	lines := bufio.NewReader(sres.Body)
	if first, _ := lines.ReadString('\n'); !strings.HasPrefix(first, ":") {
		t.Fatalf("stream did not start with a comment: %q", first)
	}
	lines.ReadString('\n')

	code, body := c.do("GET", "/mock/"+proj.ID+"/users/42?x=1", "")
	if code != 200 || !strings.Contains(string(body), `"id":"42"`) {
		t.Fatalf("mock = %d %s", code, body)
	}
	if code, _ := c.do("GET", "/mock/"+proj.ID+"/nope", ""); code != 404 {
		t.Fatalf("unmatched mock = %d, want 404", code)
	}

	done := make(chan string, 1)
	go func() {
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				done <- ""
				return
			}
			if strings.HasPrefix(line, "data: ") {
				done <- line
				return
			}
		}
	}()
	select {
	case line := <-done:
		if !strings.Contains(line, `"/users/42"`) {
			t.Fatalf("stream event = %s", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no stream event")
	}

	var logs []struct {
		Path         string `json:"path"`
		Status       int    `json:"status"`
		ResponseBody string `json:"response_body"`
		RuleMatched  bool   `json:"rule_matched"`
	}
	c.json("GET", "/api/projects/"+proj.ID+"/logs", "", http.StatusOK, &logs)
	if len(logs) != 2 || logs[0].Path != "/nope" || logs[0].RuleMatched || logs[1].Status != 200 || !logs[1].RuleMatched {
		t.Fatalf("logs = %+v", logs)
	}

	// Disable the rule: the mock stops answering.
	c.json("PATCH", "/api/projects/"+proj.ID+"/rules/"+ru.ID, `{"enabled":false}`, http.StatusOK, nil)
	if code, _ := c.do("GET", "/mock/"+proj.ID+"/users/42", ""); code != 404 {
		t.Fatalf("disabled rule mock = %d, want 404", code)
	}

	// Another user cannot see the project, its rules or its logs.
	c.json("POST", "/auth/register", `{"email":"x@y.co","password":"correct horse battery","name":"X"}`, http.StatusCreated, nil)
	c.json("POST", "/auth/login", `{"email":"x@y.co","password":"correct horse battery"}`, http.StatusOK, &login)
	other := &client{t: t, base: srv.URL, token: login.AccessToken}
	for _, path := range []string{"", "/rules", "/logs"} {
		if code, _ := other.do("GET", "/api/projects/"+proj.ID+path, ""); code != http.StatusNotFound {
			t.Fatalf("other user GET project%s = %d, want 404", path, code)
		}
	}
}
