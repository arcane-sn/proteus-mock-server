package rule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/httpx"
	"github.com/proteus/proteus-mock-server/apps/server/internal/template"
)

// ProjectGetter checks that a project belongs to a user. *project.ProjectRepository implements it.
type ProjectGetter interface {
	Owns(ctx context.Context, ownerID, id string) (bool, error)
}

// RuleHandler serves the rule routes of a project. Every route needs
// auth.Authenticate and only touches rules of projects the caller owns.
type RuleHandler struct {
	projects ProjectGetter
	rules    *RuleRepository
	runtime  *Runtime
}

// NewRuleHandler returns a RuleHandler.
func NewRuleHandler(projects ProjectGetter, rules *RuleRepository) *RuleHandler {
	return &RuleHandler{projects: projects, rules: rules, runtime: NewRuntime()}
}

// WithRuntime makes the handler manage the given Runtime (share it with the mock handler).
func (h *RuleHandler) WithRuntime(rt *Runtime) *RuleHandler {
	h.runtime = rt
	return h
}

// Mount registers the rule routes on r (r must already use auth.Authenticate).
func (h *RuleHandler) Mount(r chi.Router) {
	r.Get("/projects/{id}/rules", h.list)
	r.Post("/projects/{id}/rules", h.create)
	r.Get("/projects/{id}/rules/{ruleID}", h.get)
	r.Put("/projects/{id}/rules/{ruleID}", h.update)
	r.Patch("/projects/{id}/rules/{ruleID}", h.patch)
	r.Delete("/projects/{id}/rules/{ruleID}", h.delete)
	r.Get("/projects/{id}/state", h.getState)
	r.Delete("/projects/{id}/state", h.resetState)
}

type ruleRequest struct {
	Method          string            `json:"method"`
	Path            string            `json:"path"`
	ResponseStatus  int               `json:"response_status"`
	ResponseHeaders map[string]string `json:"response_headers"`
	ResponseBody    string            `json:"response_body"`
	Enabled         *bool             `json:"enabled"`

	Priority         int               `json:"priority"`
	QueryConditions  []Condition       `json:"query_conditions"`
	HeaderConditions []Condition       `json:"header_conditions"`
	BodyConditions   []BodyCondition   `json:"body_conditions"`
	DelayMs          int               `json:"delay_ms"`
	Fault            string            `json:"fault"`
	ResponseMode     string            `json:"response_mode"`
	Responses        []Response        `json:"responses"`
	StateSet         map[string]string `json:"state_set"`
	Dataset          json.RawMessage   `json:"dataset"`
	DatasetConfig    DatasetConfig     `json:"dataset_config"`
}

type ruleResponse struct {
	ID              string            `json:"id"`
	ProjectID       string            `json:"project_id"`
	Method          string            `json:"method"`
	Path            string            `json:"path"`
	ResponseStatus  int               `json:"response_status"`
	ResponseHeaders map[string]string `json:"response_headers"`
	ResponseBody    string            `json:"response_body"`
	Enabled         bool              `json:"enabled"`

	Priority         int               `json:"priority"`
	QueryConditions  []Condition       `json:"query_conditions"`
	HeaderConditions []Condition       `json:"header_conditions"`
	BodyConditions   []BodyCondition   `json:"body_conditions"`
	DelayMs          int               `json:"delay_ms"`
	Fault            string            `json:"fault"`
	ResponseMode     string            `json:"response_mode"`
	Responses        []Response        `json:"responses"`
	StateSet         map[string]string `json:"state_set"`
	// Dataset is only filled by GET of a single rule; other responses carry dataset_size.
	Dataset       json.RawMessage `json:"dataset,omitempty"`
	DatasetConfig DatasetConfig   `json:"dataset_config"`
	DatasetSize   int             `json:"dataset_size"`
}

func toResponse(r *Rule) ruleResponse {
	hdr := r.ResponseHeaders
	if hdr == nil {
		hdr = map[string]string{}
	}
	out := ruleResponse{
		ID: r.ID, ProjectID: r.ProjectID, Method: r.Method, Path: r.Path,
		ResponseStatus: r.ResponseStatus, ResponseHeaders: hdr, ResponseBody: r.ResponseBody, Enabled: r.Enabled,
		Priority: r.Priority, QueryConditions: r.QueryConditions, HeaderConditions: r.HeaderConditions,
		BodyConditions: r.BodyConditions, DelayMs: r.DelayMs, Fault: r.Fault, ResponseMode: r.ResponseMode,
		Responses: r.Responses, StateSet: r.StateSet, DatasetConfig: r.DatasetConfig, DatasetSize: r.DatasetSize,
	}
	if out.QueryConditions == nil {
		out.QueryConditions = []Condition{}
	}
	if out.HeaderConditions == nil {
		out.HeaderConditions = []Condition{}
	}
	if out.BodyConditions == nil {
		out.BodyConditions = []BodyCondition{}
	}
	if out.Responses == nil {
		out.Responses = []Response{}
	}
	if out.StateSet == nil {
		out.StateSet = map[string]string{}
	}
	if out.ResponseMode == "" {
		out.ResponseMode = "single"
	}
	return out
}

var validMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true,
}

// validate normalises and checks the editable fields of r.
func validate(r *Rule) error {
	r.Method = strings.ToUpper(strings.TrimSpace(r.Method))
	if !validMethods[r.Method] {
		return errors.New("method must be one of GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS")
	}
	r.Path = strings.TrimSpace(r.Path)
	if !strings.HasPrefix(r.Path, "/") {
		return errors.New("path must start with /")
	}
	if r.ResponseStatus < 100 || r.ResponseStatus > 599 {
		return errors.New("response_status must be between 100 and 599")
	}
	if _, err := template.Parse(r.ResponseBody); err != nil {
		return fmt.Errorf("response_body: %w", err)
	}
	for name, value := range r.ResponseHeaders {
		if strings.TrimSpace(name) == "" {
			return errors.New("response header names must not be empty")
		}
		if _, err := template.Parse(value); err != nil {
			return fmt.Errorf("response header %q: %w", name, err)
		}
	}
	return validateEngine(r)
}

// authorize returns (userID, projectID) when the caller owns the project; otherwise it writes the error.
func (h *RuleHandler) authorize(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	uid, ok := httpx.UserID(w, r)
	if !ok {
		return "", "", false
	}
	pid := chi.URLParam(r, "id")
	owns, err := h.projects.Owns(r.Context(), uid, pid)
	if err != nil || !owns {
		if err == nil {
			httpx.WriteError(w, http.StatusNotFound, "project not found")
		} else {
			slog.Error("rules: get project", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		}
		return "", "", false
	}
	return uid, pid, true
}

// load returns the rule of the URL when it belongs to the project; otherwise it writes the error.
func (h *RuleHandler) load(w http.ResponseWriter, r *http.Request, pid string) (*Rule, bool) {
	rule, err := h.rules.Get(r.Context(), chi.URLParam(r, "ruleID"))
	if err == nil && rule.ProjectID != pid {
		err = ErrNotFound
	}
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "rule not found")
		} else {
			slog.Error("rules: get", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		}
		return nil, false
	}
	return rule, true
}

func (h *RuleHandler) internal(w http.ResponseWriter, op string, err error) {
	slog.Error("rules: "+op, "err", err)
	httpx.WriteError(w, http.StatusInternalServerError, "internal error")
}

func (h *RuleHandler) list(w http.ResponseWriter, r *http.Request) {
	_, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	list, err := h.rules.ListByProject(r.Context(), pid, nil)
	if err != nil {
		h.internal(w, "list", err)
		return
	}
	out := make([]ruleResponse, 0, len(list))
	for _, ru := range list {
		out = append(out, toResponse(ru))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *RuleHandler) create(w http.ResponseWriter, r *http.Request) {
	uid, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	var req ruleRequest
	if !httpx.DecodeLimit(w, r, &req, MaxDatasetBytes+httpx.MaxBodyBytes) {
		return
	}
	ru := &Rule{
		ProjectID: pid, Method: req.Method, Path: req.Path, ResponseStatus: req.ResponseStatus,
		ResponseHeaders: req.ResponseHeaders, ResponseBody: req.ResponseBody, Enabled: req.Enabled == nil || *req.Enabled,
	}
	applyEngine(ru, req)
	if err := validate(ru); err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := h.rules.Create(r.Context(), uid, ru); err != nil {
		h.internal(w, "create", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toResponse(ru))
}

func (h *RuleHandler) get(w http.ResponseWriter, r *http.Request) {
	_, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	ru, ok := h.load(w, r, pid)
	if !ok {
		return
	}
	out := toResponse(ru)
	out.Dataset = ru.Dataset
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *RuleHandler) update(w http.ResponseWriter, r *http.Request) {
	uid, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	ru, ok := h.load(w, r, pid)
	if !ok {
		return
	}
	var req ruleRequest
	if !httpx.DecodeLimit(w, r, &req, MaxDatasetBytes+httpx.MaxBodyBytes) {
		return
	}
	ru.Method, ru.Path, ru.ResponseStatus = req.Method, req.Path, req.ResponseStatus
	ru.ResponseHeaders, ru.ResponseBody = req.ResponseHeaders, req.ResponseBody
	if req.Enabled != nil {
		ru.Enabled = *req.Enabled
	}
	applyEngine(ru, req)
	h.save(w, r, uid, ru)
}

// patch only changes the enabled flag (the dashboard toggle).
func (h *RuleHandler) patch(w http.ResponseWriter, r *http.Request) {
	uid, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	ru, ok := h.load(w, r, pid)
	if !ok {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	if req.Enabled == nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "enabled is required")
		return
	}
	ru.Enabled = *req.Enabled
	h.save(w, r, uid, ru)
}

func (h *RuleHandler) save(w http.ResponseWriter, r *http.Request, uid string, ru *Rule) {
	if err := validate(ru); err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := h.rules.Update(r.Context(), uid, ru); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "rule not found")
			return
		}
		h.internal(w, "update", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(ru))
}

func (h *RuleHandler) delete(w http.ResponseWriter, r *http.Request) {
	uid, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	ru, ok := h.load(w, r, pid)
	if !ok {
		return
	}
	if err := h.rules.SoftDelete(r.Context(), uid, ru.ID); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "rule not found")
			return
		}
		h.internal(w, "delete", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// applyEngine copies the rule-engine fields of req onto ru.
func applyEngine(ru *Rule, req ruleRequest) {
	ru.Priority, ru.QueryConditions, ru.HeaderConditions = req.Priority, req.QueryConditions, req.HeaderConditions
	ru.BodyConditions, ru.DelayMs, ru.Fault = req.BodyConditions, req.DelayMs, req.Fault
	ru.ResponseMode, ru.Responses, ru.StateSet = req.ResponseMode, req.Responses, req.StateSet
	ru.Dataset, ru.DatasetConfig = req.Dataset, req.DatasetConfig
}

func (h *RuleHandler) getState(w http.ResponseWriter, r *http.Request) {
	_, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"state": h.runtime.State(pid), "hits": h.runtime.Hits(pid)})
}

func (h *RuleHandler) resetState(w http.ResponseWriter, r *http.Request) {
	_, pid, ok := h.authorize(w, r)
	if !ok {
		return
	}
	h.runtime.Reset(pid)
	w.WriteHeader(http.StatusNoContent)
}
