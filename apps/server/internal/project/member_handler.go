package project

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/httpx"
)

// MemberHandler serves the member routes of a project. Only the owner may use them.
type MemberHandler struct {
	projects *ProjectRepository
	members  *ProjectMemberRepository
}

// NewMemberHandler returns a MemberHandler.
func NewMemberHandler(projects *ProjectRepository, members *ProjectMemberRepository) *MemberHandler {
	return &MemberHandler{projects: projects, members: members}
}

// Mount registers the member routes on r (r must already use auth.Authenticate).
func (h *MemberHandler) Mount(r chi.Router) {
	r.Get("/projects/{id}/members", h.list)
	r.Post("/projects/{id}/members", h.add)
	r.Delete("/projects/{id}/members/{userID}", h.remove)
}

type memberResponse struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Role   string `json:"role"`
}

func toMemberResponse(m MemberUser) memberResponse {
	return memberResponse{UserID: m.UserID, Email: m.Email, Name: m.Name, Role: m.Role}
}

// authorize returns (userID, projectID) when the caller may use the route:
// owner for write routes, owner or member when readOnly is true.
func (h *MemberHandler) authorize(w http.ResponseWriter, r *http.Request, readOnly bool) (string, string, bool) {
	uid, ok := httpx.UserID(w, r)
	if !ok {
		return "", "", false
	}
	pid := chi.URLParam(r, "id")
	role, err := h.projects.Role(r.Context(), uid, pid)
	if err != nil {
		slog.Error("members: role", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return "", "", false
	}
	switch {
	case role == "":
		httpx.WriteError(w, http.StatusNotFound, "project not found")
	case role != "owner" && !readOnly:
		httpx.WriteError(w, http.StatusForbidden, "only the project owner can manage members")
	default:
		return uid, pid, true
	}
	return "", "", false
}

func (h *MemberHandler) list(w http.ResponseWriter, r *http.Request) {
	_, pid, ok := h.authorize(w, r, true)
	if !ok {
		return
	}
	users, err := h.members.ListUsers(r.Context(), pid)
	if err != nil {
		slog.Error("members: list", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	out := make([]memberResponse, 0, len(users))
	for _, u := range users {
		out = append(out, toMemberResponse(u))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *MemberHandler) add(w http.ResponseWriter, r *http.Request) {
	uid, pid, ok := h.authorize(w, r, false)
	if !ok {
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	email := strings.TrimSpace(req.Email)
	if email == "" {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "email is required")
		return
	}
	u, err := h.members.AddByEmail(r.Context(), uid, pid, email)
	switch {
	case errors.Is(err, ErrUnknownUser):
		httpx.WriteError(w, http.StatusNotFound, "no user with that email")
	case errors.Is(err, ErrAlreadyMember):
		httpx.WriteError(w, http.StatusConflict, "user already has access to this project")
	case err != nil:
		slog.Error("members: add", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
	default:
		httpx.WriteJSON(w, http.StatusCreated, toMemberResponse(*u))
	}
}

func (h *MemberHandler) remove(w http.ResponseWriter, r *http.Request) {
	uid, pid, ok := h.authorize(w, r, false)
	if !ok {
		return
	}
	err := h.members.RemoveUser(r.Context(), uid, pid, chi.URLParam(r, "userID"))
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "member not found")
	case err != nil:
		slog.Error("members: remove", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
