package project

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

const handlerSecret = "test-secret-test-secret-test-secret"

func call(t *testing.T, h http.Handler, method, path, userID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if userID != "" {
		tok, err := auth.IssueAccessJWT([]byte(handlerSecret), userID, auth.RoleUser, time.Minute, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestProjectRoutesScopeDataByUser(t *testing.T) {
	db := store.OpenTest(t)
	a := newUser(t, db, "a@example.com")
	b := newUser(t, db, "b@example.com")
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(auth.Authenticate(handlerSecret))
		NewProjectHandler(NewProjectRepository(db)).Mount(r)
	})

	if rec := call(t, r, http.MethodGet, "/projects", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous list = %d, want 401", rec.Code)
	}

	rec := call(t, r, http.MethodPost, "/projects", a.ID, `{"name":"mine"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	path := "/projects/" + created.ID

	if rec := call(t, r, http.MethodGet, path, a.ID, ""); rec.Code != http.StatusOK {
		t.Fatalf("owner get = %d", rec.Code)
	}
	// User B sees the record as not found for every operation.
	if rec := call(t, r, http.MethodGet, path, b.ID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("other get = %d, want 404", rec.Code)
	}
	if rec := call(t, r, http.MethodPut, path, b.ID, `{"name":"hacked"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("other update = %d, want 404", rec.Code)
	}
	if rec := call(t, r, http.MethodDelete, path, b.ID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("other delete = %d, want 404", rec.Code)
	}
	rec = call(t, r, http.MethodGet, "/projects", b.ID, "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("other list = %d %s, want empty", rec.Code, rec.Body)
	}

	// The data is untouched and the owner can still modify it.
	rec = call(t, r, http.MethodGet, path, a.ID, "")
	if !strings.Contains(rec.Body.String(), `"mine"`) {
		t.Fatalf("project changed by other user: %s", rec.Body)
	}
	if rec := call(t, r, http.MethodPut, path, a.ID, `{"name":"renamed"}`); rec.Code != http.StatusOK {
		t.Fatalf("owner update = %d", rec.Code)
	}
	if rec := call(t, r, http.MethodDelete, path, a.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("owner delete = %d", rec.Code)
	}
	if rec := call(t, r, http.MethodGet, path, a.ID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("deleted get = %d, want 404", rec.Code)
	}
}

func TestProjectRepositoryScopesByOwner(t *testing.T) {
	ctx := t.Context()
	db := store.OpenTest(t)
	a := newUser(t, db, "a@example.com")
	b := newUser(t, db, "b@example.com")
	repo := NewProjectRepository(db)
	p := &Project{OwnerID: a.ID, Name: "one"}
	if err := repo.Create(ctx, a.ID, p); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, b.ID, p.ID); err != ErrNotFound {
		t.Fatalf("Get other = %v, want ErrNotFound", err)
	}
	if err := repo.Update(ctx, b.ID, &Project{ID: p.ID, OwnerID: b.ID, Name: "x"}); err != ErrNotFound {
		t.Fatalf("Update other = %v, want ErrNotFound", err)
	}
	if err := repo.SoftDelete(ctx, b.ID, b.ID, p.ID); err != ErrNotFound {
		t.Fatalf("SoftDelete other = %v, want ErrNotFound", err)
	}
	if got, err := repo.Get(ctx, a.ID, p.ID); err != nil || got.Name != "one" {
		t.Fatalf("owner project changed: %+v %v", got, err)
	}
}
