package project

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
)

const maxBodyBytes = 1 << 20

// ProjectHandler serves the project routes. Every route needs Authenticate and
// only reads or writes projects owned by the authenticated user.
type ProjectHandler struct {
	projects *ProjectRepository
}

// NewProjectHandler returns a ProjectHandler.
func NewProjectHandler(projects *ProjectRepository) *ProjectHandler {
	return &ProjectHandler{projects: projects}
}

// Mount registers the project routes on r (r must already use auth.Authenticate).
func (h *ProjectHandler) Mount(r chi.Router) {
	r.Get("/projects", h.list)
	r.Post("/projects", h.create)
	r.Get("/projects/{id}", h.get)
	r.Put("/projects/{id}", h.update)
	r.Delete("/projects/{id}", h.delete)
}

type projectRequest struct {
	Name     string  `json:"name"`
	ProxyURL *string `json:"proxy_url"` // nil keeps the current value on update
}

type projectResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`

	ProxyURL string `json:"proxy_url"`
}

func toResponse(p *Project) projectResponse {
	return projectResponse{ID: p.ID, Name: p.Name, Role: "owner", ProxyURL: p.ProxyURL}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// userID returns the authenticated user id; it writes 401 when there is none.
func userID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing, invalid or expired access token")
		return "", false
	}
	return id.UserID, true
}

func decodeName(w http.ResponseWriter, r *http.Request) (projectRequest, bool) {
	var req projectRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "request body must be valid JSON with name")
		return req, false
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "name is required")
		return req, false
	}
	if req.ProxyURL != nil {
		u := strings.TrimSpace(*req.ProxyURL)
		if u != "" {
			parsed, err := url.Parse(u)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				writeError(w, http.StatusUnprocessableEntity, "proxy_url must be an http or https URL")
				return req, false
			}
		}
		req.ProxyURL = &u
	}
	return req, true
}

// failOwnerOnly maps ErrNotFound to 403 when uid is a member (owner-only route).
func (h *ProjectHandler) failOwnerOnly(w http.ResponseWriter, r *http.Request, uid, op string, err error) {
	if errors.Is(err, ErrNotFound) {
		if ok, _ := h.projects.Owns(r.Context(), uid, chi.URLParam(r, "id")); ok {
			writeError(w, http.StatusForbidden, "only the project owner can do this")
			return
		}
	}
	h.fail(w, op, err)
}

func (h *ProjectHandler) fail(w http.ResponseWriter, op string, err error) {
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	slog.Error("project: "+op, "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func (h *ProjectHandler) list(w http.ResponseWriter, r *http.Request) {
	uid, ok := userID(w, r)
	if !ok {
		return
	}
	list, roles, err := h.projects.ListForUser(r.Context(), uid)
	if err != nil {
		h.fail(w, "list", err)
		return
	}
	out := make([]projectResponse, 0, len(list))
	for i, p := range list {
		pr := toResponse(p)
		pr.Role = roles[i]
		out = append(out, pr)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *ProjectHandler) create(w http.ResponseWriter, r *http.Request) {
	uid, ok := userID(w, r)
	if !ok {
		return
	}
	req, ok := decodeName(w, r)
	if !ok {
		return
	}
	p := &Project{OwnerID: uid, Name: req.Name}
	if req.ProxyURL != nil {
		p.ProxyURL = *req.ProxyURL
	}
	if err := h.projects.Create(r.Context(), uid, p); err != nil {
		h.fail(w, "create", err)
		return
	}
	writeJSON(w, http.StatusCreated, toResponse(p))
}

func (h *ProjectHandler) get(w http.ResponseWriter, r *http.Request) {
	uid, ok := userID(w, r)
	if !ok {
		return
	}
	p, role, err := h.projects.GetAccessible(r.Context(), uid, chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, "get", err)
		return
	}
	pr := toResponse(p)
	pr.Role = role
	writeJSON(w, http.StatusOK, pr)
}

func (h *ProjectHandler) update(w http.ResponseWriter, r *http.Request) {
	uid, ok := userID(w, r)
	if !ok {
		return
	}
	req, ok := decodeName(w, r)
	if !ok {
		return
	}
	p, err := h.projects.Get(r.Context(), uid, chi.URLParam(r, "id"))
	if err != nil {
		h.failOwnerOnly(w, r, uid, "update", err)
		return
	}
	p.Name = req.Name
	if req.ProxyURL != nil {
		p.ProxyURL = *req.ProxyURL
	}
	if err := h.projects.Update(r.Context(), uid, p); err != nil {
		h.fail(w, "update", err)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(p))
}

func (h *ProjectHandler) delete(w http.ResponseWriter, r *http.Request) {
	uid, ok := userID(w, r)
	if !ok {
		return
	}
	if err := h.projects.SoftDelete(r.Context(), uid, uid, chi.URLParam(r, "id")); err != nil {
		h.failOwnerOnly(w, r, uid, "delete", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
