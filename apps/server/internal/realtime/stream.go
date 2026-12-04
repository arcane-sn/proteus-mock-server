package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
)

// heartbeat is how often idle connections get a keep-alive. A var so tests can shorten it.
var heartbeat = 15 * time.Second

// StreamHandler serves the public client endpoints: /sse/... and /ws/...
type StreamHandler struct {
	repo *Repository
	hub  *Hub
}

// NewStreamHandler returns a StreamHandler.
func NewStreamHandler(repo *Repository, hub *Hub) *StreamHandler {
	return &StreamHandler{repo: repo, hub: hub}
}

// Mount registers the public routes on r.
func (h *StreamHandler) Mount(r chi.Router) {
	r.Get("/sse/{projectID}/*", h.sse)
	r.Get("/ws/{projectID}/*", h.ws)
	r.Options("/sse/{projectID}/*", h.preflight)
	r.Options("/ws/{projectID}/*", h.preflight)
}

func (h *StreamHandler) preflight(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Last-Event-ID, Cache-Control, Content-Type")
	w.WriteHeader(http.StatusNoContent)
}

// channel finds the enabled channel of the request path or writes 404.
func (h *StreamHandler) channel(w http.ResponseWriter, r *http.Request) (*Channel, bool) {
	c, err := h.repo.FindEnabledByPath(r.Context(), chi.URLParam(r, "projectID"), normalizePath(chi.URLParam(r, "*")))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "no such channel", http.StatusNotFound)
		} else {
			slog.Error("channels: find", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
		return nil, false
	}
	return c, true
}

// lastEventID reads the Last-Event-ID header (or the lastEventId query param,
// which EventSource cannot set on the first request).
func lastEventID(r *http.Request) *int64 {
	v := r.Header.Get("Last-Event-ID")
	if v == "" {
		v = r.URL.Query().Get("lastEventId")
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

func (h *StreamHandler) sse(w http.ResponseWriter, r *http.Request) {
	c, ok := h.channel(w, r)
	if !ok {
		return
	}
	rc := http.NewResponseController(w)
	hd := w.Header()
	hd.Set("Access-Control-Allow-Origin", "*")
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-cache")
	hd.Set("Connection", "keep-alive")
	hd.Set("X-Accel-Buffering", "no")

	sub, replay, unsub := h.hub.Subscribe(c.ID, SSE, lastEventID(r))
	defer unsub()

	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	for _, e := range replay {
		if writeSSE(w, e) != nil {
			return
		}
	}
	if err := rc.Flush(); err != nil {
		return
	}

	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.Done:
			return
		case e := <-sub.C:
			if writeSSE(w, e) != nil {
				return
			}
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		}
		if rc.Flush() != nil {
			return
		}
	}
}

func writeSSE(w http.ResponseWriter, e Event) error {
	_, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.ID, e.Event, e.Data)
	return err
}

type wireEvent struct {
	ID    int64           `json:"id"`
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
	TS    time.Time       `json:"ts"`
}

func (h *StreamHandler) ws(w http.ResponseWriter, r *http.Request) {
	c, ok := h.channel(w, r)
	if !ok {
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"*"}})
	if err != nil {
		return // Accept already wrote the error response
	}
	defer conn.CloseNow()

	sub, replay, unsub := h.hub.Subscribe(c.ID, WebSocket, lastEventID(r))
	defer unsub()

	// The mock only pushes: client messages are read and dropped (the read loop also answers pings).
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	conn.SetReadLimit(1 << 20)
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}()

	send := func(e Event) error {
		b, err := json.Marshal(wireEvent{ID: e.ID, Event: e.Event, Data: e.Data, TS: e.Timestamp})
		if err != nil {
			return err
		}
		wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
		defer wcancel()
		return conn.Write(wctx, websocket.MessageText, b)
	}
	for _, e := range replay {
		if send(e) != nil {
			return
		}
	}

	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Done:
			_ = conn.Close(websocket.StatusGoingAway, "channel closed")
			return
		case e := <-sub.C:
			if send(e) != nil {
				return
			}
		case <-tick.C:
			pctx, pcancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pctx)
			pcancel()
			if err != nil {
				return
			}
		}
	}
}
