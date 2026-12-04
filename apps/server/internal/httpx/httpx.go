// Package httpx holds the small JSON and identity helpers shared by the admin API handlers.
package httpx

import (
	"encoding/json"
	"net/http"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
)

// MaxBodyBytes limits the size of an admin API request body.
const MaxBodyBytes = 1 << 20

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes {"error": msg} with the given status.
func WriteError(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, map[string]string{"error": msg})
}

// UserID returns the authenticated user id; it writes 401 when there is none.
func UserID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		WriteError(w, http.StatusUnauthorized, "missing, invalid or expired access token")
		return "", false
	}
	return id.UserID, true
}

// Decode reads a JSON body into v; it writes 400 and returns false on failure.
func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes)).Decode(v); err != nil {
		WriteError(w, http.StatusBadRequest, "request body must be valid JSON")
		return false
	}
	return true
}

// DecodeLimit is Decode with a custom body size limit.
func DecodeLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		WriteError(w, http.StatusBadRequest, "request body must be valid JSON (or is too large)")
		return false
	}
	return true
}
