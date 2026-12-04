package project

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

func TestMembersShareAccessButNotOwnership(t *testing.T) {
	db := store.OpenTest(t)
	owner := newUser(t, db, "owner@example.com")
	guest := newUser(t, db, "Guest@Example.com")
	stranger := newUser(t, db, "stranger@example.com")
	repo := NewProjectRepository(db)
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(auth.Authenticate(handlerSecret))
		NewProjectHandler(repo).Mount(r)
		NewMemberHandler(repo, NewProjectMemberRepository(db)).Mount(r)
	})

	rec := call(t, r, http.MethodPost, "/projects", owner.ID, `{"name":"shared"}`)
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	path := "/projects/" + created.ID
	members := path + "/members"

	// Not a member yet.
	if rec := call(t, r, http.MethodGet, path, guest.ID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("guest before invite = %d, want 404", rec.Code)
	}
	if rec := call(t, r, http.MethodPost, members, guest.ID, `{"email":"x"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("non-member add = %d, want 404", rec.Code)
	}

	// Owner adds (case-insensitive), rejects unknown and duplicate.
	rec = call(t, r, http.MethodPost, members, owner.ID, `{"email":"guest@example.com"}`)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"role":"member"`) {
		t.Fatalf("add = %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, r, http.MethodPost, members, owner.ID, `{"email":"guest@example.com"}`); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate = %d, want 409", rec.Code)
	}
	if rec := call(t, r, http.MethodPost, members, owner.ID, `{"email":"nobody@example.com"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown = %d, want 404", rec.Code)
	}
	if rec := call(t, r, http.MethodPost, members, owner.ID, `{"email":"owner@example.com"}`); rec.Code != http.StatusConflict {
		t.Fatalf("add owner = %d, want 409", rec.Code)
	}

	// Member can read, list members, and sees the project with role member.
	if rec := call(t, r, http.MethodGet, path, guest.ID, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"role":"member"`) {
		t.Fatalf("member get = %d %s", rec.Code, rec.Body)
	}
	rec = call(t, r, http.MethodGet, "/projects", guest.ID, "")
	if !strings.Contains(rec.Body.String(), `"role":"member"`) {
		t.Fatalf("member list = %s", rec.Body)
	}
	rec = call(t, r, http.MethodGet, members, guest.ID, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"role":"owner"`) {
		t.Fatalf("member list members = %d %s", rec.Code, rec.Body)
	}
	if ok, _ := repo.Owns(t.Context(), guest.ID, created.ID); !ok {
		t.Fatal("Owns must be true for members")
	}
	if ok, _ := repo.IsOwner(t.Context(), guest.ID, created.ID); ok {
		t.Fatal("IsOwner must be false for members")
	}

	// Member cannot rename, delete or manage members.
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPut, path, `{"name":"x"}`},
		{http.MethodDelete, path, ""},
		{http.MethodPost, members, `{"email":"stranger@example.com"}`},
		{http.MethodDelete, members + "/" + owner.ID, ""},
	} {
		if rec := call(t, r, c.method, c.path, guest.ID, c.body); rec.Code != http.StatusForbidden {
			t.Fatalf("member %s %s = %d, want 403", c.method, c.path, rec.Code)
		}
	}
	if rec := call(t, r, http.MethodGet, members, stranger.ID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("stranger members = %d, want 404", rec.Code)
	}

	// Removing revokes access.
	if rec := call(t, r, http.MethodDelete, members+"/"+guest.ID, owner.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("remove = %d", rec.Code)
	}
	if rec := call(t, r, http.MethodDelete, members+"/"+guest.ID, owner.ID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("remove twice = %d, want 404", rec.Code)
	}
	if rec := call(t, r, http.MethodGet, path, guest.ID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("removed member get = %d, want 404", rec.Code)
	}
}
