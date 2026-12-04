package importer

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/httpx"
	"github.com/proteus/proteus-mock-server/apps/server/internal/rule"
	"github.com/proteus/proteus-mock-server/apps/server/internal/template"
)

const maxImportBytes = 5 << 20

// ProjectAccess checks that a user may use a project (owner or member).
type ProjectAccess interface {
	Owns(ctx context.Context, userID, id string) (bool, error)
}

// Handler serves POST /projects/{id}/import.
type Handler struct {
	projects ProjectAccess
	rules    *rule.RuleRepository
}

// NewHandler returns a Handler.
func NewHandler(projects ProjectAccess, rules *rule.RuleRepository) *Handler {
	return &Handler{projects: projects, rules: rules}
}

// Mount registers the route on r (r must already use auth.Authenticate).
func (h *Handler) Mount(r chi.Router) { r.Post("/projects/{id}/import", h.importSpec) }

type importRequest struct {
	Format  string `json:"format"`
	Content string `json:"content"`
	Replace bool   `json:"replace"`
}

type importedRule struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Status int    `json:"status"`
}

type importResponse struct {
	Created int            `json:"created"`
	Skipped int            `json:"skipped"`
	Rules   []importedRule `json:"rules"`
}

func (h *Handler) importSpec(w http.ResponseWriter, r *http.Request) {
	uid, ok := httpx.UserID(w, r)
	if !ok {
		return
	}
	pid := chi.URLParam(r, "id")
	if owns, err := h.projects.Owns(r.Context(), uid, pid); err != nil {
		slog.Error("import: access", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	} else if !owns {
		httpx.WriteError(w, http.StatusNotFound, "project not found")
		return
	}
	var req importRequest
	if err := decodeLimited(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "request body must be valid JSON (max 5MB)")
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "content is required")
		return
	}
	specs, err := Parse(req.Format, req.Content)
	if err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	enabled := true
	existing, err := h.rules.ListByProject(r.Context(), pid, &enabled)
	if err != nil {
		slog.Error("import: list rules", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	byKey := map[string][]*rule.Rule{}
	for _, ru := range existing {
		k := ru.Method + " " + ru.Path
		byKey[k] = append(byKey[k], ru)
	}

	resp := importResponse{Rules: []importedRule{}}
	seen := map[string]bool{}
	for _, s := range specs {
		key := s.Method + " " + s.Path
		if seen[key] || !renderable(s) || (len(byKey[key]) > 0 && !req.Replace) {
			resp.Skipped++
			continue
		}
		seen[key] = true
		if req.Replace {
			for _, old := range byKey[key] {
				if err := h.rules.SoftDelete(r.Context(), uid, old.ID); err != nil && err != rule.ErrNotFound {
					slog.Error("import: replace", "err", err)
					httpx.WriteError(w, http.StatusInternalServerError, "internal error")
					return
				}
			}
		}
		ru := &rule.Rule{
			ProjectID: pid, Method: s.Method, Path: s.Path, ResponseStatus: s.Status,
			ResponseHeaders: s.Headers, ResponseBody: s.Body, Enabled: true,
		}
		if err := h.rules.Create(r.Context(), uid, ru); err != nil {
			slog.Error("import: create", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal error")
			return
		}
		resp.Created++
		resp.Rules = append(resp.Rules, importedRule{Method: s.Method, Path: s.Path, Status: s.Status})
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// renderable reports whether the spec body and headers are valid templates.
func renderable(s Spec) bool {
	if _, err := template.Parse(s.Body); err != nil {
		return false
	}
	for _, v := range s.Headers {
		if _, err := template.Parse(v); err != nil {
			return false
		}
	}
	return true
}
