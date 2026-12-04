package auth

import (
	"context"
	"net/http"
	"strings"
	"time"
)

type ctxKey struct{}

// Identity is the authenticated caller, taken from a verified access JWT.
type Identity struct {
	UserID string
	Role   string
}

// IdentityFromContext returns the authenticated identity set by Authenticate.
func IdentityFromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(Identity)
	return id, ok
}

// ContextWithIdentity returns ctx carrying id (used by Authenticate and tests).
func ContextWithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// Authenticate verifies the "Authorization: Bearer <jwt>" header (signature and
// expiry) and puts the user id and role into the request context. A missing,
// malformed, invalid or expired token returns 401.
func Authenticate(jwtSecret string) func(http.Handler) http.Handler {
	secret := []byte(jwtSecret)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
				unauthorized(w)
				return
			}
			claims, err := ParseAccessJWT(secret, strings.TrimSpace(token), time.Now())
			if err != nil {
				unauthorized(w)
				return
			}
			ctx := ContextWithIdentity(r.Context(), Identity{UserID: claims.Subject, Role: claims.Role})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, "missing, invalid or expired access token")
}

// requireAdmin must run after Authenticate: an authenticated non-admin gets 403.
func requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := IdentityFromContext(r.Context())
		if !ok {
			unauthorized(w)
			return
		}
		if id.Role != RoleAdmin {
			writeError(w, http.StatusForbidden, "admin role required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAdmin is the admin guard for future admin routes; use it after Authenticate.
func RequireAdmin(next http.Handler) http.Handler { return requireAdmin(next) }
