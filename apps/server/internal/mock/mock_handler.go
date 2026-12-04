// Package mock serves the mocked endpoints of a project.
package mock

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/core"
	"github.com/proteus/proteus-mock-server/apps/server/internal/requestlog"
	"github.com/proteus/proteus-mock-server/apps/server/internal/rule"
	"github.com/proteus/proteus-mock-server/apps/server/internal/template"
)

const maxBodyBytes = 1 << 20

// RuleLister lists the rules of a project. *rule.RuleRepository implements it.
type RuleLister interface {
	ListByProject(ctx context.Context, projectID string, enabled *bool) ([]*rule.Rule, error)
}

// Recorder stores a request log. *requestlog.Recorder implements it.
type Recorder interface {
	Record(ctx context.Context, l *requestlog.RequestLog)
}

// ProxyResolver returns the passthrough base URL of a project ("" when unset).
// *project.ProjectRepository implements it.
type ProxyResolver interface {
	ProxyURL(ctx context.Context, projectID string) (string, error)
}

const (
	proxyTimeout     = 10 * time.Second
	maxProxyBody     = 10 << 20
	defaultFaultWait = 60 * time.Second
)

// MockHandler answers requests to mocked endpoints. The path after
// "/mock/{projectID}" is matched against the rules of that project.
type MockHandler struct {
	rules     RuleLister
	datasets  datasetCache
	engine    *template.Engine
	recorder  Recorder
	runtime   *rule.Runtime
	proxy     ProxyResolver
	client    *http.Client
	faultWait time.Duration
}

// NewMockHandler returns a MockHandler.
func NewMockHandler(rules RuleLister) *MockHandler {
	return &MockHandler{
		rules: rules, engine: template.NewEngine(), runtime: rule.NewRuntime(), faultWait: defaultFaultWait,
		client: &http.Client{
			Timeout:       proxyTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// WithRecorder makes the handler log every request it answers.
func (h *MockHandler) WithRecorder(rec Recorder) *MockHandler {
	h.recorder = rec
	return h
}

// WithRuntime shares hit counters and state with the rule handler.
func (h *MockHandler) WithRuntime(rt *rule.Runtime) *MockHandler {
	h.runtime = rt
	return h
}

// WithProxy forwards requests that match no rule to the project's proxy URL.
func (h *MockHandler) WithProxy(p ProxyResolver) *MockHandler {
	h.proxy = p
	return h
}

// Mount registers the mock routes on r.
func (h *MockHandler) Mount(r chi.Router) {
	r.HandleFunc("/mock/{projectID}/*", h.serve)
}

// reply is the response of one mock request, kept so it can be logged.
type reply struct {
	status  int
	headers map[string]string
	body    string
	matched bool
	proxied bool
	delay   time.Duration
	fault   string
}

func flatten(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, v := range h {
		out[k] = strings.Join(v, ", ")
	}
	return out
}

// sleep waits d or until ctx is done; it reports whether the wait completed.
func sleep(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// abort drops the connection without a response (a reset when possible).
func abort(w http.ResponseWriter) {
	if hj, ok := w.(http.Hijacker); ok {
		if conn, _, err := hj.Hijack(); err == nil {
			if tcp, ok := conn.(*net.TCPConn); ok {
				_ = tcp.SetLinger(0)
			}
			_ = conn.Close()
			return
		}
	}
	panic(http.ErrAbortHandler)
}

func (h *MockHandler) serve(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	projectID := chi.URLParam(r, "projectID")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	var rep reply
	if err != nil {
		rep = reply{status: http.StatusBadRequest, body: "cannot read request body: " + err.Error()}
	} else {
		rep = h.resolve(r, projectID, body)
	}

	// Browser apps on other origins can call the mocks; a rule header overrides these.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodOptions && !rep.matched && !rep.proxied {
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", r.Header.Get("Access-Control-Request-Headers"))
		rep = reply{status: http.StatusNoContent}
	}

	if !sleep(r.Context(), rep.delay) {
		h.record(r, projectID, body, reply{status: 0, body: "client gave up during delay", matched: rep.matched}, start)
		return
	}
	// Logged before the connection is cut, so the log survives the abort.
	switch rep.fault {
	case rule.FaultTimeout:
		h.record(r, projectID, body, reply{status: 0, body: "fault: timeout", matched: true}, start)
		sleep(r.Context(), h.faultWait)
		abort(w)
		return
	case rule.FaultConnectionReset:
		h.record(r, projectID, body, reply{status: 0, body: "fault: connection_reset", matched: true}, start)
		abort(w)
		return
	case rule.FaultEmptyResponse:
		rep = reply{status: http.StatusOK, matched: true}
		w.Header().Set("Connection", "close")
	}

	for name, value := range rep.headers {
		w.Header().Set(name, value)
	}
	if rep.headers == nil && rep.status != http.StatusOK {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	w.WriteHeader(rep.status)
	_, _ = io.WriteString(w, rep.body)
	h.record(r, projectID, body, rep, start)
}

func (h *MockHandler) record(r *http.Request, projectID string, body []byte, rep reply, start time.Time) {
	if h.recorder == nil {
		return
	}
	h.recorder.Record(context.WithoutCancel(r.Context()), &requestlog.RequestLog{
		ProjectID: projectID, Method: r.Method, Path: "/" + chi.URLParam(r, "*"), Query: r.URL.RawQuery,
		Status: rep.status, Headers: flatten(r.Header), Body: string(body),
		ResponseHeaders: rep.headers, ResponseBody: rep.body,
		DurationMs: time.Since(start).Milliseconds(), RuleMatched: rep.matched,
	})
}

func toCore(ru *rule.Rule) core.Rule {
	cr := core.Rule{
		ID: ru.ID, Method: ru.Method, PathPattern: ru.Path, Priority: ru.Priority, CreatedAt: ru.CreatedAt,
	}
	for _, c := range ru.QueryConditions {
		cr.QueryConditions = append(cr.QueryConditions, core.Condition{Name: c.Name, Op: core.Op(c.Op), Value: c.Value})
	}
	for _, c := range ru.HeaderConditions {
		cr.HeaderConditions = append(cr.HeaderConditions, core.Condition{Name: c.Name, Op: core.Op(c.Op), Value: c.Value})
	}
	for _, c := range ru.BodyConditions {
		cr.BodyConditions = append(cr.BodyConditions, core.BodyCondition{Op: core.BodyOp(c.Op), Path: c.Path, Value: c.Value})
	}
	return cr
}

// step picks the response of this hit: the primary one, or a step of the sequence.
func step(ru *rule.Rule, hit int) rule.Response {
	s := rule.Response{Status: ru.ResponseStatus, Headers: ru.ResponseHeaders, Body: ru.ResponseBody}
	n := len(ru.Responses)
	if n > 0 {
		switch ru.ResponseMode {
		case rule.ModeSequence:
			s = ru.Responses[min(hit-1, n-1)]
		case rule.ModeCycle:
			s = ru.Responses[(hit-1)%n]
		}
	}
	if s.DelayMs <= 0 {
		s.DelayMs = ru.DelayMs
	}
	return s
}

// resolve finds the rule for r and renders its response.
func (h *MockHandler) resolve(r *http.Request, projectID string, body []byte) reply {
	enabled := true
	rules, err := h.rules.ListByProject(r.Context(), projectID, &enabled)
	if err != nil {
		slog.Error("list rules", "error", err)
		return reply{status: http.StatusInternalServerError, body: "internal error"}
	}
	byID := make(map[string]*rule.Rule, len(rules))
	coreRules := make([]core.Rule, 0, len(rules))
	for _, ru := range rules {
		byID[ru.ID] = ru
		coreRules = append(coreRules, toCore(ru))
	}

	res, err := core.Match(coreRules, core.Request{
		Method:  r.Method,
		Path:    "/" + chi.URLParam(r, "*"),
		Query:   r.URL.Query(),
		Headers: r.Header,
		Body:    body,
	})
	if err != nil {
		return reply{status: http.StatusInternalServerError, body: "match error: " + err.Error()}
	}
	switch res.Status {
	case core.NoMatch:
		if rep, ok := h.forward(r, projectID, body); ok {
			return rep
		}
		return reply{status: http.StatusNotFound, body: "404 page not found\n"}
	case core.ValidationFailed:
		return reply{status: http.StatusBadRequest, matched: true,
			body: fmt.Sprintf("request body validation failed: condition %d: %s", res.Failure.Index, res.Failure.Reason)}
	}

	matched := byID[res.Rule.ID]
	hit := h.runtime.Hit(projectID, matched.ID)
	s := step(matched, hit)
	data := template.RequestData{
		Params:  res.PathParams,
		Query:   r.URL.Query(),
		Headers: r.Header,
		Body:    body,
		Seq:     hit,
		State:   h.runtime.State(projectID),
	}
	if len(matched.StateSet) > 0 {
		values := make(map[string]string, len(matched.StateSet))
		for k, tmpl := range matched.StateSet {
			v, err := h.engine.Render(tmpl, data)
			if err != nil {
				return reply{status: http.StatusInternalServerError, body: "template error: state_set " + k + ": " + err.Error(), matched: true}
			}
			values[k] = v
		}
		h.runtime.SetState(projectID, values)
		data.State = h.runtime.State(projectID)
	}
	if matched.ResponseMode == rule.ModeDataset {
		return h.serveDataset(matched, res.PathParams, r.URL.Query())
	}
	out, err := h.engine.RenderResponse(template.ResponseTemplate{Body: s.Body, Headers: s.Headers}, data)
	if err != nil {
		// Nothing of the mock response is sent when a placeholder fails.
		return reply{status: http.StatusInternalServerError, body: "template error: " + err.Error(), matched: true}
	}
	return reply{
		status: s.Status, headers: out.Headers, body: out.Body, matched: true,
		delay: time.Duration(s.DelayMs) * time.Millisecond, fault: matched.Fault,
	}
}

var hopByHop = map[string]bool{
	"Connection": true, "Keep-Alive": true, "Proxy-Authenticate": true, "Proxy-Authorization": true,
	"Te": true, "Trailer": true, "Transfer-Encoding": true, "Upgrade": true,
	// Dropped so the transport negotiates compression itself and sets the length.
	"Accept-Encoding": true, "Content-Length": true,
}

// forward sends an unmatched request to the project's proxy URL. ok is false
// when the project has no proxy configured.
func (h *MockHandler) forward(r *http.Request, projectID string, body []byte) (reply, bool) {
	if h.proxy == nil {
		return reply{}, false
	}
	base, err := h.proxy.ProxyURL(r.Context(), projectID)
	if err != nil {
		slog.Error("proxy url", "error", err)
		return reply{}, false
	}
	if base == "" {
		return reply{}, false
	}
	target := strings.TrimRight(base, "/") + "/" + chi.URLParam(r, "*")
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, bytes.NewReader(body))
	if err != nil {
		return reply{status: http.StatusBadGateway, body: "bad gateway: " + err.Error(), proxied: true}, true
	}
	for name, vals := range r.Header {
		if !hopByHop[http.CanonicalHeaderKey(name)] {
			req.Header[name] = vals
		}
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return reply{status: http.StatusBadGateway, body: "bad gateway: " + err.Error(), proxied: true}, true
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxProxyBody))
	if err != nil {
		return reply{status: http.StatusBadGateway, body: "bad gateway: " + err.Error(), proxied: true}, true
	}
	headers := map[string]string{}
	for name, vals := range resp.Header {
		if !hopByHop[http.CanonicalHeaderKey(name)] {
			headers[name] = strings.Join(vals, ", ")
		}
	}
	return reply{status: resp.StatusCode, headers: headers, body: string(data), proxied: true}, true
}
