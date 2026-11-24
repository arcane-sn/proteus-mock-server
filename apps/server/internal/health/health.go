// Package health exposes the liveness endpoint.
package health

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Mount registers the health routes on r.
func Mount(r chi.Router) {
	r.Get("/healthz", handler)
}

func handler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
