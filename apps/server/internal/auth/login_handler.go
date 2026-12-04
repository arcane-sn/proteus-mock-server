package auth

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

const (
	// RefreshCookieName is the cookie that carries the opaque refresh token.
	RefreshCookieName = "refresh_token"
	// AuthCookiePath limits the refresh cookie to the auth endpoints.
	AuthCookiePath = "/auth"

	invalidCredentialsMsg = "invalid email or password"
)

// LoginHandler serves POST /auth/login.
type LoginHandler struct {
	users           *UserRepository
	tokens          *RefreshTokenRepository
	jwtSecret       []byte
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
}

// NewLoginHandler returns a LoginHandler.
func NewLoginHandler(users *UserRepository, tokens *RefreshTokenRepository, jwtSecret string,
	accessTokenTTL, refreshTokenTTL time.Duration) *LoginHandler {
	return &LoginHandler{
		users: users, tokens: tokens, jwtSecret: []byte(jwtSecret),
		accessTokenTTL: accessTokenTTL, refreshTokenTTL: refreshTokenTTL,
	}
}

// Mount registers the login route on r.
func (h *LoginHandler) Mount(r chi.Router) {
	r.Post("/auth/login", h.ServeHTTP)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
}

// SetRefreshCookie sets the refresh cookie: Secure, HttpOnly, SameSite=Strict,
// limited to the auth endpoints, Max-Age = ttl.
func SetRefreshCookie(w http.ResponseWriter, token string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    token,
		Path:     AuthCookiePath,
		MaxAge:   int(ttl.Seconds()),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// ServeHTTP verifies the credentials and returns an access JWT plus a refresh cookie.
func (h *LoginHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRegisterBodyBytes))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "request body must be valid JSON with email and password")
		return
	}

	user, err := h.users.GetByEmail(r.Context(), req.Email)
	switch {
	case errors.Is(err, ErrNotFound):
		DummyVerifyPassword(req.Password)
		writeError(w, http.StatusUnauthorized, invalidCredentialsMsg)
		return
	case err != nil:
		slog.Error("login: find user", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if ok, err := VerifyPassword(req.Password, user.PasswordHash); err != nil || !ok {
		if err != nil {
			slog.Error("login: verify password", "err", err)
		}
		writeError(w, http.StatusUnauthorized, invalidCredentialsMsg)
		return
	}

	now := time.Now().UTC()
	access, err := IssueAccessJWT(h.jwtSecret, user.ID, user.Role, h.accessTokenTTL, now)
	if err != nil {
		slog.Error("login: issue access token", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	refresh, hash, err := NewRefreshToken()
	if err != nil {
		slog.Error("login: new refresh token", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	rt := &RefreshToken{UserID: user.ID, TokenHash: hash, ExpiresAt: now.Add(h.refreshTokenTTL)}
	if err := h.tokens.Create(r.Context(), user.ID, rt); err != nil {
		slog.Error("login: store refresh token", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	SetRefreshCookie(w, refresh, h.refreshTokenTTL)
	writeJSON(w, http.StatusOK, loginResponse{
		AccessToken: access, TokenType: "Bearer", ExpiresIn: int(h.accessTokenTTL.Seconds()),
	})
}
