package realtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/httpx"
	"github.com/proteus/proteus-mock-server/apps/server/internal/template"
)

const (
	maxSequenceSteps = 20
	maxSequenceDelay = 5 * time.Minute
	maxEventName     = 100
)

var pathRe = regexp.MustCompile(`^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$`)

// ProjectGetter checks that a project belongs to a user. *project.ProjectRepository implements it.
type ProjectGetter interface {
	Owns(ctx context.Context, ownerID, id string) (bool, error)
}

// Handler serves the authenticated channel admin routes.
type Handler struct {
	projects ProjectGetter
	repo     *Repository
	hub      *Hub
	engine   *template.Engine
}

// NewHandler returns a Handler.
func NewHandler(projects ProjectGetter, repo *Repository, hub *Hub) *Handler {
	return &Handler{projects: projects, repo: repo, hub: hub, engine: template.NewEngine()}
}

// Mount registers the admin routes on r (r must already use auth.Authenticate).
func (h *Handler) Mount(r chi.Router) {
	r.Get("/realtime/templates", h.templates)
	r.Get("/projects/{id}/channels", h.list)
	r.Post("/projects/{id}/channels", h.create)
	r.Get("/projects/{id}/channels/{cid}", h.get)
	r.Put("/projects/{id}/channels/{cid}", h.update)
	r.Delete("/projects/{id}/channels/{cid}", h.delete)
	r.Post("/projects/{id}/channels/{cid}/events", h.publish)
	r.Get("/projects/{id}/channels/{cid}/events", h.history)
	r.Post("/projects/{id}/channels/{cid}/sequence", h.sequence)
}

type channelRequest struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled"`
}

type channelResponse struct {
	ID          string `json:"id"`
	ProjectID   string `json:"project_id"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Clients     Counts `json:"clients"`
}

func (h *Handler) toResponse(c *Channel) channelResponse {
	return channelResponse{ID: c.ID, ProjectID: c.ProjectID, Name: c.Name, Path: c.Path,
		Description: c.Description, Enabled: c.Enabled, Clients: h.hub.Counts(c.ID)}
}

func normalizePath(p string) string { return strings.Trim(strings.TrimSpace(p), "/") }

func validate(c *Channel) error {
	c.Path = normalizePath(c.Path)
	if !pathRe.MatchString(c.Path) {
		return errors.New("path must be a slug of letters, digits, - _ and /, e.g. payments")
	}
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		c.Name = c.Path
	}
	return nil
}

func (h *Handler) authorize(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	uid, ok := httpx.UserID(w, r)
	if !ok {
		return "", "", false
	}
	pid := chi.URLParam(r, "id")
	owns, err := h.projects.Owns(r.Context(), uid, pid)
	if err != nil {
		h.internal(w, "get project", err)
		return "", "", false
	}
	if !owns {
		httpx.WriteError(w, http.StatusNotFound, "project not found")
		return "", "", false
	}
	return uid, pid, true
}

func (h *Handler) load(w http.ResponseWriter, r *http.Request, pid string) (*Channel, bool) {
	c, err := h.repo.Get(r.Context(), chi.URLParam(r, "cid"))
	if err == nil && c.ProjectID != pid {
		err = ErrNotFound
	}
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "channel not found")
		} else {
			h.internal(w, "get", err)
		}
		return nil, false
	}
	return c, true
}

func (h *Handler) internal(w http.ResponseWriter, op string, err error) {
	slog.Error("channels: "+op, "err", err)
	httpx.WriteError(w, http.StatusInternalServerError, "internal error")
}

// writeSaveError maps a repository error of create/update.
func (h *Handler) writeSaveError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, ErrDuplicatePath):
		httpx.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "channel not found")
	default:
		h.internal(w, op, err)
	}
}

func (h *Handler) templates(w http.ResponseWriter, r *http.Request) {
	if _, ok := httpx.UserID(w, r); !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, paymentTemplates())
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	_, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	list, err := h.repo.ListByProject(r.Context(), pid)
	if err != nil {
		h.internal(w, "list", err)
		return
	}
	out := make([]channelResponse, 0, len(list))
	for _, c := range list {
		out = append(out, h.toResponse(c))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	uid, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	var req channelRequest
	if !httpx.Decode(w, r, &req) {
		return
	}
	c := &Channel{ProjectID: pid, Name: req.Name, Path: req.Path, Description: req.Description,
		Enabled: req.Enabled == nil || *req.Enabled}
	if err := validate(c); err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := h.repo.Create(r.Context(), uid, c); err != nil {
		h.writeSaveError(w, "create", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, h.toResponse(c))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	_, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	c, ok := h.load(w, r, pid)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.toResponse(c))
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	uid, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	c, ok := h.load(w, r, pid)
	if !ok {
		return
	}
	var req channelRequest
	if !httpx.Decode(w, r, &req) {
		return
	}
	oldPath, wasEnabled := c.Path, c.Enabled
	c.Name, c.Path, c.Description = req.Name, req.Path, req.Description
	if req.Enabled != nil {
		c.Enabled = *req.Enabled
	}
	if err := validate(c); err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := h.repo.Update(r.Context(), uid, c); err != nil {
		h.writeSaveError(w, "update", err)
		return
	}
	// Clients are tied to the old path/enabled state: disconnect them.
	if c.Path != oldPath || (wasEnabled && !c.Enabled) {
		h.hub.Remove(c.ID)
	}
	httpx.WriteJSON(w, http.StatusOK, h.toResponse(c))
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	uid, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	c, ok := h.load(w, r, pid)
	if !ok {
		return
	}
	if err := h.repo.SoftDelete(r.Context(), uid, c.ID); err != nil {
		h.writeSaveError(w, "delete", err)
		return
	}
	h.hub.Remove(c.ID)
	w.WriteHeader(http.StatusNoContent)
}

type eventRequest struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

func validateEventName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxEventName {
		return "", fmt.Errorf("event must be 1-%d characters", maxEventName)
	}
	if strings.ContainsAny(name, "\r\n") {
		return "", errors.New("event must not contain line breaks")
	}
	return name, nil
}

// renderData resolves the {{...}} placeholders inside every string value of
// the JSON document data (object keys are left alone). Rendering values, not
// the raw text, cannot break the JSON.
func (h *Handler) renderData(data json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return json.RawMessage("null"), nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("data must be valid JSON: %w", err)
	}
	if dec.More() {
		return nil, errors.New("data must be a single JSON value")
	}
	v, err := h.renderValue(v)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (h *Handler) renderValue(v any) (any, error) {
	switch t := v.(type) {
	case string:
		return h.engine.Render(t, template.RequestData{})
	case []any:
		for i := range t {
			r, err := h.renderValue(t[i])
			if err != nil {
				return nil, err
			}
			t[i] = r
		}
	case map[string]any:
		for k := range t {
			r, err := h.renderValue(t[k])
			if err != nil {
				return nil, err
			}
			t[k] = r
		}
	}
	return v, nil
}

func (h *Handler) publish(w http.ResponseWriter, r *http.Request) {
	_, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	c, ok := h.load(w, r, pid)
	if !ok {
		return
	}
	var req eventRequest
	if !httpx.Decode(w, r, &req) {
		return
	}
	name, err := validateEventName(req.Event)
	if err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	data, err := h.renderData(req.Data)
	if err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.hub.Publish(c.ID, name, data))
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	_, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	c, ok := h.load(w, r, pid)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.hub.History(c.ID))
}

type sequenceRequest struct {
	Steps []SequenceStep `json:"steps"`
}

func (h *Handler) sequence(w http.ResponseWriter, r *http.Request) {
	_, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	c, ok := h.load(w, r, pid)
	if !ok {
		return
	}
	var req sequenceRequest
	if !httpx.Decode(w, r, &req) {
		return
	}
	if len(req.Steps) == 0 || len(req.Steps) > maxSequenceSteps {
		httpx.WriteError(w, http.StatusUnprocessableEntity, fmt.Sprintf("steps must contain 1-%d items", maxSequenceSteps))
		return
	}
	var total time.Duration
	for i := range req.Steps {
		s := &req.Steps[i]
		name, err := validateEventName(s.Event)
		if err != nil {
			httpx.WriteError(w, http.StatusUnprocessableEntity, fmt.Sprintf("step %d: %v", i+1, err))
			return
		}
		s.Event = name
		if s.DelayMs < 0 {
			httpx.WriteError(w, http.StatusUnprocessableEntity, fmt.Sprintf("step %d: delay_ms must not be negative", i+1))
			return
		}
		total += time.Duration(s.DelayMs) * time.Millisecond
		if total > maxSequenceDelay {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "total delay must not exceed 5 minutes")
			return
		}
		// Validate now; the data is rendered again when the step is sent so each step gets fresh values.
		if _, err := h.renderData(s.Data); err != nil {
			httpx.WriteError(w, http.StatusUnprocessableEntity, fmt.Sprintf("step %d: %v", i+1, err))
			return
		}
	}
	go h.runSequence(h.hub.Context(c.ID), c.ID, req.Steps)
	httpx.WriteJSON(w, http.StatusAccepted, map[string]int{"steps": len(req.Steps)})
}

func (h *Handler) runSequence(ctx context.Context, channelID string, steps []SequenceStep) {
	for _, s := range steps {
		if s.DelayMs > 0 {
			t := time.NewTimer(time.Duration(s.DelayMs) * time.Millisecond)
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
		} else if ctx.Err() != nil {
			return
		}
		data, err := h.renderData(s.Data)
		if err != nil {
			slog.Error("channels: sequence step", "err", err)
			return
		}
		h.hub.Publish(channelID, s.Event, data)
	}
}
