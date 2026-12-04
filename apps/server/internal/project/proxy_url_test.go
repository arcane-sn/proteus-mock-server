package project

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

func TestProjectProxyURL(t *testing.T) {
	db := store.OpenTest(t)
	a := newUser(t, db, "a@example.com")
	repo := NewProjectRepository(db)
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(auth.Authenticate(handlerSecret))
		NewProjectHandler(repo).Mount(r)
	})

	rec := call(t, r, http.MethodPost, "/projects", a.ID, `{"name":"p","proxy_url":"https://api.example.com/v1"}`)
	var p projectResponse
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &p) != nil || p.ProxyURL != "https://api.example.com/v1" {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	if got, _ := repo.ProxyURL(context.Background(), p.ID); got != "https://api.example.com/v1" {
		t.Errorf("repo ProxyURL = %q", got)
	}
	// Omitting proxy_url on update keeps it; "" clears it.
	call(t, r, http.MethodPut, "/projects/"+p.ID, a.ID, `{"name":"renamed"}`)
	if got, _ := repo.ProxyURL(context.Background(), p.ID); got == "" {
		t.Error("rename wiped proxy_url")
	}
	call(t, r, http.MethodPut, "/projects/"+p.ID, a.ID, `{"name":"renamed","proxy_url":""}`)
	if got, _ := repo.ProxyURL(context.Background(), p.ID); got != "" {
		t.Errorf("proxy_url not cleared: %q", got)
	}
	for _, bad := range []string{"ftp://x.com", "not a url", "http://"} {
		if rec := call(t, r, http.MethodPut, "/projects/"+p.ID, a.ID, `{"name":"x","proxy_url":"`+bad+`"}`); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("proxy_url %q = %d, want 422", bad, rec.Code)
		}
	}
}
