package auth

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
)

const maxRegisterBodyBytes = 1 << 20

// RegisterHandler serves POST /auth/register.
type RegisterHandler struct {
	users         *UserRepository
	signupEnabled bool
}

// NewRegisterHandler returns a RegisterHandler. signupEnabled is the SIGNUP_ENABLED
// config; the very first registration is allowed even when it is false.
func NewRegisterHandler(users *UserRepository, signupEnabled bool) *RegisterHandler {
	return &RegisterHandler{users: users, signupEnabled: signupEnabled}
}

// Mount registers the register route on r.
func (h *RegisterHandler) Mount(r chi.Router) {
	r.Post("/auth/register", h.ServeHTTP)
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type registerResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

// ServeHTTP validates the input, hashes the password and registers the user.
func (h *RegisterHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRegisterBodyBytes))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "request body must be valid JSON with email and password")
		return
	}

	email, err := NormalizeEmail(req.Email)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	hash, err := HashPassword(req.Password)
	if err != nil {
		slog.Error("register: hash password", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	u := &User{Email: email, PasswordHash: hash}
	switch err := h.users.Register(r.Context(), h.signupEnabled, u); {
	case err == nil:
		writeJSON(w, http.StatusCreated, registerResponse{ID: u.ID, Email: u.Email, Role: u.Role})
	case errors.Is(err, ErrSignupClosed):
		writeError(w, http.StatusForbidden, "signup is closed")
	case errors.Is(err, ErrEmailTaken):
		writeError(w, http.StatusConflict, "email already registered")
	default:
		slog.Error("register: create user", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
