package requestlog

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/httpx"
)

// ProjectGetter checks that a project belongs to a user. *project.ProjectRepository implements it.
type ProjectGetter interface {
	Owns(ctx context.Context, ownerID, id string) (bool, error)
}

// LogHandler serves the request-log routes of a project.
type LogHandler struct {
	projects ProjectGetter
	logs     *RequestLogRepository
	hub      *Hub
}

// NewLogHandler returns a LogHandler.
func NewLogHandler(projects ProjectGetter, logs *RequestLogRepository, hub *Hub) *LogHandler {
	return &LogHandler{projects: projects, logs: logs, hub: hub}
}

// Mount registers the routes on r (r must already use auth.Authenticate).
func (h *LogHandler) Mount(r chi.Router) {
	r.Get("/projects/{id}/logs", h.list)
	r.Get("/projects/{id}/logs/stream", h.stream)
}

// LogResponse is the JSON shape of a request log.
type LogResponse struct {
	ID              string            `json:"id"`
	Method          string            `json:"method"`
	Path            string            `json:"path"`
	Query           string            `json:"query"`
	Status          int               `json:"status"`
	RequestHeaders  map[string]string `json:"request_headers"`
	RequestBody     string            `json:"request_body"`
	ResponseHeaders map[string]string `json:"response_headers"`
	ResponseBody    string            `json:"response_body"`
	DurationMs      int64             `json:"duration_ms"`
	RuleMatched     bool              `json:"rule_matched"`
	LoggedAt        time.Time         `json:"logged_at"`
}

// ToResponse converts a RequestLog to its JSON shape.
func ToResponse(l *RequestLog) LogResponse {
	return LogResponse{
		ID: l.ID, Method: l.Method, Path: l.Path, Query: l.Query, Status: l.Status,
		RequestHeaders: l.Headers, RequestBody: l.Body,
		ResponseHeaders: l.ResponseHeaders, ResponseBody: l.ResponseBody,
		DurationMs: l.DurationMs, RuleMatched: l.RuleMatched, LoggedAt: l.LoggedAt,
	}
}

// authorize returns the project id when the caller owns it; otherwise it writes the error.
func (h *LogHandler) authorize(w http.ResponseWriter, r *http.Request) (string, bool) {
	uid, ok := httpx.UserID(w, r)
	if !ok {
		return "", false
	}
	id := chi.URLParam(r, "id")
	owns, err := h.projects.Owns(r.Context(), uid, id)
	if err != nil || !owns {
		if err == nil {
			httpx.WriteError(w, http.StatusNotFound, "project not found")
		} else {
			slog.Error("logs: get project", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		}
		return "", false
	}
	return id, true
}

func intParam(r *http.Request, name string, def, max int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || v < 0 {
		return def
	}
	if max > 0 && v > max {
		return max
	}
	return v
}

func (h *LogHandler) list(w http.ResponseWriter, r *http.Request) {
	id, ok := h.authorize(w, r)
	if !ok {
		return
	}
	logs, err := h.logs.ListByProject(r.Context(), id, intParam(r, "limit", 50, 200), intParam(r, "offset", 0, 0))
	if err != nil {
		slog.Error("logs: list", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	out := make([]LogResponse, 0, len(logs))
	for _, l := range logs {
		out = append(out, ToResponse(l))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// stream sends each new log of the project as a Server-Sent Event named "log".
func (h *LogHandler) stream(w http.ResponseWriter, r *http.Request) {
	id, ok := h.authorize(w, r)
	if !ok {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.WriteError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	ch, unsubscribe := h.hub.Subscribe(id)
	defer unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case l := <-ch:
			b, err := json.Marshal(ToResponse(l))
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: log\ndata: %s\n\n", b)
			flusher.Flush()
		}
	}
}
