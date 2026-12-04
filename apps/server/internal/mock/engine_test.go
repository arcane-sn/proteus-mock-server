package mock

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/rule"
)

func newServer(t *testing.T, h *MockHandler) *httptest.Server {
	t.Helper()
	r := chi.NewRouter()
	h.Mount(r)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, method, url, body string, hdr map[string]string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func rl(id, method, path, body string) *rule.Rule {
	return &rule.Rule{ID: id, Method: method, Path: path, ResponseStatus: 200, ResponseBody: body,
		Enabled: true, CreatedAt: time.Now()}
}

func TestConditionsAndPriority(t *testing.T) {
	generic := rl("a", "GET", "/pay", "generic")
	vip := rl("b", "GET", "/pay", "vip")
	vip.Priority = 5
	vip.QueryConditions = []rule.Condition{{Name: "tier", Op: "equals", Value: "gold"}}
	vip.HeaderConditions = []rule.Condition{{Name: "X-Key", Op: "exists"}}
	srv := newServer(t, NewMockHandler(fakeRules{rules: []*rule.Rule{generic, vip}}))

	if _, b := do(t, "GET", srv.URL+"/mock/p/pay?tier=gold", "", map[string]string{"X-Key": "1"}); b != "vip" {
		t.Errorf("got %q, want vip", b)
	}
	if _, b := do(t, "GET", srv.URL+"/mock/p/pay?tier=gold", "", nil); b != "generic" {
		t.Errorf("missing header: got %q, want generic", b)
	}
}

func TestBodyValidationFailureIs400(t *testing.T) {
	ru := rl("a", "POST", "/pay", "ok")
	ru.BodyConditions = []rule.BodyCondition{{Op: "json_path_equals", Path: "currency", Value: "IDR"}}
	srv := newServer(t, NewMockHandler(fakeRules{rules: []*rule.Rule{ru}}))

	if code, _ := do(t, "POST", srv.URL+"/mock/p/pay", `{"currency":"IDR"}`, nil); code != 200 {
		t.Errorf("valid body: %d", code)
	}
	code, body := do(t, "POST", srv.URL+"/mock/p/pay", `{"currency":"USD"}`, nil)
	if code != 400 || !strings.Contains(body, "validation failed") {
		t.Errorf("got %d %q, want 400 validation failed", code, body)
	}
}

func TestDelay(t *testing.T) {
	ru := rl("a", "GET", "/slow", "ok")
	ru.DelayMs = 120
	srv := newServer(t, NewMockHandler(fakeRules{rules: []*rule.Rule{ru}}))
	start := time.Now()
	do(t, "GET", srv.URL+"/mock/p/slow", "", nil)
	if d := time.Since(start); d < 120*time.Millisecond {
		t.Errorf("answered after %v, want >= 120ms", d)
	}
}

func TestSequenceAndCycle(t *testing.T) {
	steps := []rule.Response{{Status: 202, Body: "pending #{{seq}}"}, {Status: 200, Body: "paid"}}
	seq := rl("s", "GET", "/seq", "")
	seq.ResponseMode, seq.Responses = rule.ModeSequence, steps
	cyc := rl("c", "GET", "/cyc", "")
	cyc.ResponseMode, cyc.Responses = rule.ModeCycle, steps
	srv := newServer(t, NewMockHandler(fakeRules{rules: []*rule.Rule{seq, cyc}}))

	want := []string{"202 pending #1", "200 paid", "200 paid"}
	for i, w := range want {
		code, b := do(t, "GET", srv.URL+"/mock/p/seq", "", nil)
		if got := itoa(code) + " " + b; got != w {
			t.Errorf("sequence %d: got %q, want %q", i, got, w)
		}
	}
	want = []string{"202 pending #1", "200 paid", "202 pending #3"}
	for i, w := range want {
		code, b := do(t, "GET", srv.URL+"/mock/p/cyc", "", nil)
		if got := itoa(code) + " " + b; got != w {
			t.Errorf("cycle %d: got %q, want %q", i, got, w)
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestStatefulMock(t *testing.T) {
	create := rl("w", "POST", "/orders", "created")
	create.StateSet = map[string]string{"order": "{{request.body.id}}"}
	read := rl("r", "GET", "/orders/last", "last={{state.order}}")
	h := NewMockHandler(fakeRules{rules: []*rule.Rule{create, read}})
	srv := newServer(t, h)

	if _, b := do(t, "GET", srv.URL+"/mock/p/orders/last", "", nil); b != "last=" {
		t.Errorf("before write: %q", b)
	}
	do(t, "POST", srv.URL+"/mock/p/orders", `{"id":"o-9"}`, nil)
	if _, b := do(t, "GET", srv.URL+"/mock/p/orders/last", "", nil); b != "last=o-9" {
		t.Errorf("after write: %q", b)
	}
	// state is per project
	if _, b := do(t, "GET", srv.URL+"/mock/other/orders/last", "", nil); b != "last=" {
		t.Errorf("other project leaked state: %q", b)
	}
	h.runtime.Reset("p")
	if _, b := do(t, "GET", srv.URL+"/mock/p/orders/last", "", nil); b != "last=" {
		t.Errorf("after reset: %q", b)
	}
}

func TestFaults(t *testing.T) {
	reset := rl("r", "GET", "/reset", "x")
	reset.Fault = rule.FaultConnectionReset
	empty := rl("e", "GET", "/empty", "x")
	empty.Fault = rule.FaultEmptyResponse
	hang := rl("h", "GET", "/hang", "x")
	hang.Fault = rule.FaultTimeout
	h := NewMockHandler(fakeRules{rules: []*rule.Rule{reset, empty, hang}})
	h.faultWait = 50 * time.Millisecond
	srv := newServer(t, h)

	if _, err := http.Get(srv.URL + "/mock/p/reset"); err == nil {
		t.Error("connection_reset: want a transport error")
	}
	if code, b := do(t, "GET", srv.URL+"/mock/p/empty", "", nil); code != 200 || b != "" {
		t.Errorf("empty_response: %d %q", code, b)
	}
	if _, err := http.Get(srv.URL + "/mock/p/hang"); err == nil {
		t.Error("timeout: want connection dropped after the wait")
	}
}

type fakeProxy string

func (f fakeProxy) ProxyURL(_ context.Context, _ string) (string, error) { return string(f), nil }

func TestProxyPassthrough(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Up", "1")
		w.WriteHeader(201)
		_, _ = w.Write([]byte(r.Method + " " + r.URL.RequestURI() + " " + string(b) + " " + r.Header.Get("X-In")))
	}))
	defer upstream.Close()

	matched := rl("a", "GET", "/mocked", "mine")
	srv := newServer(t, NewMockHandler(fakeRules{rules: []*rule.Rule{matched}}).WithProxy(fakeProxy(upstream.URL+"/base/")))

	if _, b := do(t, "GET", srv.URL+"/mock/p/mocked", "", nil); b != "mine" {
		t.Errorf("matched rule must win: %q", b)
	}
	code, b := do(t, "POST", srv.URL+"/mock/p/real/x?a=1", "hello", map[string]string{"X-In": "yes"})
	if code != 201 || b != "POST /base/real/x?a=1 hello yes" {
		t.Errorf("proxied: %d %q", code, b)
	}

	dead := newServer(t, NewMockHandler(fakeRules{}).WithProxy(fakeProxy("http://127.0.0.1:1")))
	if code, _ := do(t, "GET", dead.URL+"/mock/p/x", "", nil); code != 502 {
		t.Errorf("dead upstream: %d, want 502", code)
	}
	none := newServer(t, NewMockHandler(fakeRules{}).WithProxy(fakeProxy("")))
	if code, _ := do(t, "GET", none.URL+"/mock/p/x", "", nil); code != 404 {
		t.Errorf("no proxy: %d, want 404", code)
	}
}
