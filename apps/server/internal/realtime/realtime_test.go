package realtime

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
	"github.com/proteus/proteus-mock-server/apps/server/internal/project"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

type env struct {
	srv       *httptest.Server
	hub       *Hub
	owner     *auth.User
	other     *auth.User
	projectID string
}

// setup starts a server with the admin routes (identity taken from X-Test-User)
// and the public stream routes.
func setup(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	db := store.OpenTest(t)
	users := auth.NewUserRepository(db)
	owner := &auth.User{Email: "o@example.com", Name: "O", PasswordHash: "h"}
	other := &auth.User{Email: "x@example.com", Name: "X", PasswordHash: "h"}
	for _, u := range []*auth.User{owner, other} {
		if err := users.Create(ctx, "", u); err != nil {
			t.Fatal(err)
		}
	}
	projects := project.NewProjectRepository(db)
	p := &project.Project{OwnerID: owner.ID, Name: "p"}
	if err := projects.Create(ctx, owner.ID, p); err != nil {
		t.Fatal(err)
	}

	hub := NewHub()
	repo := NewRepository(db)
	r := chi.NewRouter()
	NewStreamHandler(repo, hub).Mount(r)
	r.Route("/api", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if id := req.Header.Get("X-Test-User"); id != "" {
					req = req.WithContext(auth.ContextWithIdentity(req.Context(), auth.Identity{UserID: id}))
				}
				next.ServeHTTP(w, req)
			})
		})
		NewHandler(projects, repo, hub).Mount(r)
	})
	srv := httptest.NewServer(r)
	t.Cleanup(func() { hub.Close(); srv.Close() })
	return &env{srv: srv, hub: hub, owner: owner, other: other, projectID: p.ID}
}

func (e *env) do(t *testing.T, user, method, path string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, e.srv.URL+"/api"+path, rd)
	if user != "" {
		req.Header.Set("X-Test-User", user)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func (e *env) createChannel(t *testing.T, path string) channelResponse {
	t.Helper()
	code, b := e.do(t, e.owner.ID, "POST", "/projects/"+e.projectID+"/channels", map[string]any{"name": "Payments", "path": path})
	if code != http.StatusCreated {
		t.Fatalf("create channel: %d %s", code, b)
	}
	var c channelResponse
	_ = json.Unmarshal(b, &c)
	return c
}

func TestHubPublishSubscribeReplayAndDrop(t *testing.T) {
	h := NewHub()
	defer h.Close()
	sub, _, unsub := h.Subscribe("c1", SSE, nil)
	_, _, unsubWS := h.Subscribe("c1", WebSocket, nil)
	if got := h.Counts("c1"); got != (Counts{SSE: 1, WebSocket: 1}) {
		t.Fatalf("counts = %+v", got)
	}
	e := h.Publish("c1", "a", json.RawMessage(`1`))
	if e.ID != 1 || e.Delivered != 2 {
		t.Fatalf("event = %+v", e)
	}
	if got := <-sub.C; got.Event != "a" {
		t.Fatalf("got %+v", got)
	}
	unsubWS()
	if got := h.Counts("c1"); got != (Counts{SSE: 1}) {
		t.Fatalf("counts after unsub = %+v", got)
	}

	// A client that never reads misses events beyond its buffer but publish does not block.
	for i := 0; i < 60; i++ {
		h.Publish("c1", "b", json.RawMessage(`2`))
	}
	if last := h.Publish("c1", "z", json.RawMessage(`3`)); last.Delivered != 0 {
		t.Fatalf("full subscriber delivered = %d", last.Delivered)
	}
	unsub()

	after := int64(60)
	_, replay, un := h.Subscribe("c1", SSE, &after)
	defer un()
	if len(replay) != 2 || replay[0].ID != after+1 || replay[1].Event != "z" {
		t.Fatalf("replay = %+v", replay)
	}
	hist := h.History("c1")
	if len(hist) != historySize || hist[0].Event != "z" {
		t.Fatalf("history len=%d first=%+v", len(hist), hist[0])
	}
}

func TestHubCloseAndRemoveEndSubscribers(t *testing.T) {
	h := NewHub()
	a, _, _ := h.Subscribe("c1", SSE, nil)
	b, _, _ := h.Subscribe("c2", SSE, nil)
	h.Remove("c1")
	select {
	case <-a.Done:
	default:
		t.Fatal("removed channel subscriber not done")
	}
	h.Close()
	select {
	case <-b.Done:
	default:
		t.Fatal("closed hub subscriber not done")
	}
	if c, _, _ := h.Subscribe("c3", SSE, nil); c.Done == nil {
		t.Fatal("nil done")
	} else {
		select {
		case <-c.Done:
		default:
			t.Fatal("subscribe on closed hub should be done")
		}
	}
}

func TestChannelCRUDValidationAndAuthz(t *testing.T) {
	e := setup(t)
	base := "/projects/" + e.projectID + "/channels"

	if code, _ := e.do(t, "", "GET", base, nil); code != http.StatusUnauthorized {
		t.Fatalf("no user: %d", code)
	}
	if code, _ := e.do(t, e.other.ID, "GET", base, nil); code != http.StatusNotFound {
		t.Fatalf("non-owner: %d", code)
	}
	if code, _ := e.do(t, e.owner.ID, "POST", base, map[string]any{"path": "bad path!"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("bad path: %d", code)
	}

	c := e.createChannel(t, "/payments/")
	if c.Path != "payments" || c.Name != "Payments" || !c.Enabled {
		t.Fatalf("created = %+v", c)
	}
	if code, _ := e.do(t, e.owner.ID, "POST", base, map[string]any{"path": "payments"}); code != http.StatusConflict {
		t.Fatalf("duplicate path: %d", code)
	}

	code, b := e.do(t, e.owner.ID, "PUT", base+"/"+c.ID, map[string]any{"name": "Pay", "path": "pay/v1", "description": "d", "enabled": false})
	var u channelResponse
	_ = json.Unmarshal(b, &u)
	if code != http.StatusOK || u.Path != "pay/v1" || u.Enabled || u.Description != "d" {
		t.Fatalf("update: %d %s", code, b)
	}
	// The old path is free again.
	e.createChannel(t, "payments")

	code, b = e.do(t, e.owner.ID, "GET", base, nil)
	var list []channelResponse
	_ = json.Unmarshal(b, &list)
	if code != http.StatusOK || len(list) != 2 {
		t.Fatalf("list: %d %s", code, b)
	}
	if code, _ := e.do(t, e.owner.ID, "DELETE", base+"/"+c.ID, nil); code != http.StatusNoContent {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := e.do(t, e.owner.ID, "GET", base+"/"+c.ID, nil); code != http.StatusNotFound {
		t.Fatalf("get deleted: %d", code)
	}
}

func TestTemplatesEndpoint(t *testing.T) {
	e := setup(t)
	code, b := e.do(t, e.owner.ID, "GET", "/realtime/templates", nil)
	var tp Templates
	if err := json.Unmarshal(b, &tp); err != nil || code != http.StatusOK {
		t.Fatalf("templates: %d %v", code, err)
	}
	if len(tp.Events) != 5 || tp.Events[0].Name != "payment.pending" || len(tp.Sequences) != 2 {
		t.Fatalf("templates = %+v", tp)
	}
	if code, _ := e.do(t, "", "GET", "/realtime/templates", nil); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: %d", code)
	}
}

// sseClient reads frames of an SSE response.
type sseClient struct {
	resp *http.Response
	rd   *bufio.Reader
}

func connectSSE(t *testing.T, url, lastID string) *sseClient {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return &sseClient{resp: resp, rd: bufio.NewReader(resp.Body)}
}

// next returns the next frame as its raw text (comments included).
func (c *sseClient) next(t *testing.T) string {
	t.Helper()
	var sb strings.Builder
	for {
		line, err := c.rd.ReadString('\n')
		if err != nil {
			t.Fatalf("read sse: %v (got %q)", err, sb.String())
		}
		if line == "\n" {
			return sb.String()
		}
		sb.WriteString(line)
	}
}

func waitClients(t *testing.T, e *env, id string, want Counts) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if e.hub.Counts(id) == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("clients = %+v, want %+v", e.hub.Counts(id), want)
}

func TestSSEPublishAndLastEventID(t *testing.T) {
	e := setup(t)
	c := e.createChannel(t, "payments")
	base := "/projects/" + e.projectID + "/channels/" + c.ID

	if resp, _ := http.Get(e.srv.URL + "/sse/" + e.projectID + "/nope"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown channel: %d", resp.StatusCode)
	}

	cl := connectSSE(t, e.srv.URL+"/sse/"+e.projectID+"/payments", "")
	if ct := cl.resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content-type = %q", ct)
	}
	if cl.resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("missing CORS header")
	}
	if got := cl.next(t); got != ": connected\n" {
		t.Fatalf("first frame = %q", got)
	}
	waitClients(t, e, c.ID, Counts{SSE: 1})

	code, b := e.do(t, e.owner.ID, "POST", base+"/events", map[string]any{
		"event": "payment.success", "data": map[string]any{"payment_id": "{{uuid}}", "amount": 1500000000000, "n": []any{"{{timestamp}}"}},
	})
	var ev Event
	_ = json.Unmarshal(b, &ev)
	if code != http.StatusOK || ev.ID != 1 || ev.Delivered != 1 {
		t.Fatalf("publish: %d %s", code, b)
	}
	frame := cl.next(t)
	if !strings.HasPrefix(frame, "id: 1\nevent: payment.success\ndata: {") {
		t.Fatalf("frame = %q", frame)
	}
	if strings.Contains(frame, "{{") || !strings.Contains(frame, `"amount":1500000000000`) {
		t.Fatalf("placeholders not rendered or number mangled: %q", frame)
	}
	if _, b := e.do(t, e.owner.ID, "POST", base+"/events", map[string]any{"event": "payment.failed", "data": 1}); len(b) == 0 {
		t.Fatal("empty publish response")
	}
	cl.next(t)

	// A reconnect with Last-Event-ID replays only newer buffered events.
	re := connectSSE(t, e.srv.URL+"/sse/"+e.projectID+"/payments", "1")
	if got := re.next(t); got != ": connected\n" {
		t.Fatalf("reconnect first frame = %q", got)
	}
	if got := re.next(t); !strings.HasPrefix(got, "id: 2\nevent: payment.failed\n") {
		t.Fatalf("replayed frame = %q", got)
	}

	// History is newest first.
	_, b = e.do(t, e.owner.ID, "GET", base+"/events", nil)
	var hist []Event
	_ = json.Unmarshal(b, &hist)
	if len(hist) != 2 || hist[0].ID != 2 || hist[1].Event != "payment.success" {
		t.Fatalf("history = %s", b)
	}

	// Deleting the channel ends the stream.
	e.do(t, e.owner.ID, "DELETE", base, nil)
	if _, err := cl.rd.ReadString('\n'); err != io.EOF {
		t.Fatalf("stream after delete: %v", err)
	}
}

func TestSSEHeartbeat(t *testing.T) {
	old := heartbeat
	heartbeat = 30 * time.Millisecond
	defer func() { heartbeat = old }()
	e := setup(t)
	e.createChannel(t, "payments")
	cl := connectSSE(t, e.srv.URL+"/sse/"+e.projectID+"/payments", "")
	cl.next(t)
	if got := cl.next(t); got != ": ping\n" {
		t.Fatalf("heartbeat = %q", got)
	}
}

func TestPublishValidation(t *testing.T) {
	e := setup(t)
	c := e.createChannel(t, "payments")
	base := "/projects/" + e.projectID + "/channels/" + c.ID + "/events"
	for name, body := range map[string]any{
		"empty event":   map[string]any{"event": " "},
		"newline event": map[string]any{"event": "a\nb"},
		"bad template":  map[string]any{"event": "x", "data": map[string]any{"a": "{{oops"}},
	} {
		if code, b := e.do(t, e.owner.ID, "POST", base, body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, code, b)
		}
	}
	// Missing data is published as null.
	code, b := e.do(t, e.owner.ID, "POST", base, map[string]any{"event": "ping"})
	if code != http.StatusOK || !strings.Contains(string(b), `"data":null`) {
		t.Fatalf("no data: %d %s", code, b)
	}
}

func TestSequence(t *testing.T) {
	e := setup(t)
	c := e.createChannel(t, "payments")
	base := "/projects/" + e.projectID + "/channels/" + c.ID + "/sequence"

	if code, _ := e.do(t, e.owner.ID, "POST", base, map[string]any{"steps": []any{}}); code != http.StatusUnprocessableEntity {
		t.Fatalf("empty steps: %d", code)
	}
	tooMany := make([]map[string]any, 21)
	for i := range tooMany {
		tooMany[i] = map[string]any{"event": "x"}
	}
	if code, _ := e.do(t, e.owner.ID, "POST", base, map[string]any{"steps": tooMany}); code != http.StatusUnprocessableEntity {
		t.Fatalf("too many steps: %d", code)
	}
	long := []map[string]any{{"event": "x", "delay_ms": 200000}, {"event": "y", "delay_ms": 200000}}
	if code, _ := e.do(t, e.owner.ID, "POST", base, map[string]any{"steps": long}); code != http.StatusUnprocessableEntity {
		t.Fatalf("total delay: %d", code)
	}

	cl := connectSSE(t, e.srv.URL+"/sse/"+e.projectID+"/payments", "")
	cl.next(t)
	waitClients(t, e, c.ID, Counts{SSE: 1})
	code, b := e.do(t, e.owner.ID, "POST", base, map[string]any{"steps": []map[string]any{
		{"event": "payment.pending", "data": map[string]any{"id": "{{uuid}}"}},
		{"event": "payment.success", "delay_ms": 50},
	}})
	if code != http.StatusAccepted || !strings.Contains(string(b), `"steps":2`) {
		t.Fatalf("sequence: %d %s", code, b)
	}
	if got := cl.next(t); !strings.Contains(got, "event: payment.pending") {
		t.Fatalf("first = %q", got)
	}
	if got := cl.next(t); !strings.Contains(got, "event: payment.success") {
		t.Fatalf("second = %q", got)
	}

	// Deleting the channel cancels a running sequence.
	e.do(t, e.owner.ID, "POST", base, map[string]any{"steps": []map[string]any{{"event": "late", "delay_ms": 300}}})
	e.do(t, e.owner.ID, "DELETE", "/projects/"+e.projectID+"/channels/"+c.ID, nil)
	time.Sleep(450 * time.Millisecond)
	if h := e.hub.History(c.ID); len(h) != 0 {
		t.Fatalf("sequence ran after delete: %+v", h)
	}
}

func TestWebSocket(t *testing.T) {
	e := setup(t)
	c := e.createChannel(t, "payments")
	base := "/projects/" + e.projectID + "/channels/" + c.ID

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(e.srv.URL, "http") + "/ws/" + e.projectID + "/payments"

	if _, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(e.srv.URL, "http")+"/ws/"+e.projectID+"/nope", nil); err == nil || resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown channel dial: err=%v resp=%v", err, resp)
	}

	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"http://app.example"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	waitClients(t, e, c.ID, Counts{WebSocket: 1})

	e.do(t, e.owner.ID, "POST", base+"/events", map[string]any{"event": "payment.success", "data": map[string]any{"id": "{{uuid}}"}})
	_, msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got wireEvent
	if err := json.Unmarshal(msg, &got); err != nil || got.ID != 1 || got.Event != "payment.success" || got.TS.IsZero() {
		t.Fatalf("frame = %s (%v)", msg, err)
	}
	if strings.Contains(string(got.Data), "{{") {
		t.Fatalf("data not rendered: %s", got.Data)
	}

	// Client messages are ignored.
	if err := conn.Write(ctx, websocket.MessageText, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	e.do(t, e.owner.ID, "POST", base+"/events", map[string]any{"event": "again"})
	if _, msg, err = conn.Read(ctx); err != nil || !strings.Contains(string(msg), `"again"`) {
		t.Fatalf("second frame = %s (%v)", msg, err)
	}

	// Closing the hub closes the socket with "going away".
	e.hub.Close()
	_, _, err = conn.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Fatalf("close status = %v (%v)", websocket.CloseStatus(err), err)
	}
}
