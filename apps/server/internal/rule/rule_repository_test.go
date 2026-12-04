package rule

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
	"github.com/proteus/proteus-mock-server/apps/server/internal/project"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

func setup(t *testing.T) (*sql.DB, *RuleRepository, *auth.User, *project.Project) {
	t.Helper()
	ctx := context.Background()
	db := store.OpenTest(t)
	u := &auth.User{Email: "o@example.com", Name: "O", PasswordHash: "h"}
	if err := auth.NewUserRepository(db).Create(ctx, "", u); err != nil {
		t.Fatal(err)
	}
	p := &project.Project{OwnerID: u.ID, Name: "p"}
	if err := project.NewProjectRepository(db).Create(ctx, u.ID, p); err != nil {
		t.Fatal(err)
	}
	return db, NewRuleRepository(db), u, p
}

func TestRuleCRUDAndAudit(t *testing.T) {
	ctx := context.Background()
	db, repo, u, p := setup(t)
	editor := &auth.User{Email: "e@example.com", Name: "E", PasswordHash: "h"}
	if err := auth.NewUserRepository(db).Create(ctx, "", editor); err != nil {
		t.Fatal(err)
	}

	r := &Rule{ProjectID: p.ID, Method: "GET", Path: "/a", ResponseStatus: 200,
		ResponseHeaders: map[string]string{"Content-Type": "application/json"}, ResponseBody: "{}", Enabled: true}
	if err := repo.Create(ctx, u.ID, r); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.ResponseHeaders, r.ResponseHeaders) || !got.Enabled || got.CreatedBy != u.ID || got.UpdatedBy != u.ID {
		t.Fatalf("unexpected rule: %+v", got)
	}

	var raw string
	if err := db.QueryRow("SELECT response_headers FROM rules WHERE id = ?", r.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != `{"Content-Type":"application/json"}` {
		t.Fatalf("headers not stored as JSON text: %q", raw)
	}

	r.Path, r.ResponseStatus, r.Enabled, r.ResponseHeaders = "/b", 404, false, nil
	if err := repo.Update(ctx, editor.ID, r); err != nil {
		t.Fatal(err)
	}
	got, _ = repo.Get(ctx, r.ID)
	if got.Path != "/b" || got.ResponseStatus != 404 || got.Enabled || got.UpdatedBy != editor.ID || got.CreatedBy != u.ID {
		t.Fatalf("update wrong: %+v", got)
	}
}

func TestRuleListEnabledFilter(t *testing.T) {
	ctx := context.Background()
	_, repo, u, p := setup(t)
	for _, enabled := range []bool{true, false, true} {
		r := &Rule{ProjectID: p.ID, Method: "GET", Path: "/x", ResponseStatus: 200, Enabled: enabled}
		if err := repo.Create(ctx, u.ID, r); err != nil {
			t.Fatal(err)
		}
	}
	all, err := repo.ListByProject(ctx, p.ID, nil)
	if err != nil || len(all) != 3 {
		t.Fatalf("all = %d, %v", len(all), err)
	}
	yes, no := true, false
	if on, _ := repo.ListByProject(ctx, p.ID, &yes); len(on) != 2 {
		t.Fatalf("enabled = %d", len(on))
	}
	if off, _ := repo.ListByProject(ctx, p.ID, &no); len(off) != 1 {
		t.Fatalf("disabled = %d", len(off))
	}
}

func TestRuleSoftDeleteHidesRowButKeepsIt(t *testing.T) {
	ctx := context.Background()
	db, repo, u, p := setup(t)
	r := &Rule{ProjectID: p.ID, Method: "GET", Path: "/a", ResponseStatus: 200, Enabled: true}
	if err := repo.Create(ctx, u.ID, r); err != nil {
		t.Fatal(err)
	}
	if err := repo.SoftDelete(ctx, u.ID, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if list, _ := repo.ListByProject(ctx, p.ID, nil); len(list) != 0 {
		t.Fatalf("deleted rule listed: %v", list)
	}
	var by sql.NullString
	var at sql.NullTime
	if err := db.QueryRow("SELECT deleted_at, deleted_by FROM rules WHERE id = ?", r.ID).Scan(&at, &by); err != nil {
		t.Fatalf("row must remain: %v", err)
	}
	if !at.Valid || by.String != u.ID {
		t.Fatalf("deleted audit not filled: %v %v", at, by)
	}
	if err := repo.SoftDelete(ctx, u.ID, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete want ErrNotFound, got %v", err)
	}
}
