package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

// RefreshHandler serves POST /auth/refresh and POST /auth/logout.
type RefreshHandler struct {
	service        *RefreshService
	accessTokenTTL time.Duration
	refreshTTL     time.Duration
}

// NewRefreshHandler returns a RefreshHandler.
func NewRefreshHandler(service *RefreshService, accessTokenTTL, refreshTokenTTL time.Duration) *RefreshHandler {
	return &RefreshHandler{service: service, accessTokenTTL: accessTokenTTL, refreshTTL: refreshTokenTTL}
}

// Mount registers the refresh and logout routes on r.
func (h *RefreshHandler) Mount(r chi.Router) {
	r.Post("/auth/refresh", h.Refresh)
	r.Post("/auth/logout", h.Logout)
}

// ClearRefreshCookie expires the refresh cookie on the client.
func ClearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     AuthCookiePath,
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

func refreshCookieValue(r *http.Request) string {
	c, err := r.Cookie(RefreshCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// Refresh rotates the refresh token and returns a new access JWT.
func (h *RefreshHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	access, next, err := h.service.Refresh(r.Context(), refreshCookieValue(r))
	if errors.Is(err, ErrInvalidRefreshToken) {
		ClearRefreshCookie(w)
		writeError(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}
	if err != nil {
		slog.Error("refresh", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	SetRefreshCookie(w, next, h.refreshTTL)
	writeJSON(w, http.StatusOK, loginResponse{
		AccessToken: access, TokenType: "Bearer", ExpiresIn: int(h.accessTokenTTL.Seconds()),
	})
}

// Logout revokes the presented refresh token and clears the cookie. It always succeeds
// for the client, even without a valid session.
func (h *RefreshHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Logout(r.Context(), refreshCookieValue(r)); err != nil {
		slog.Error("logout", "err", err)
	}
	ClearRefreshCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
