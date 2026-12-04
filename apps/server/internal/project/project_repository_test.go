package project

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
	"github.com/proteus/proteus-mock-server/apps/server/internal/rule"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

func newUser(t *testing.T, db *sql.DB, email string) *auth.User {
	t.Helper()
	u := &auth.User{Email: email, Name: "Name", PasswordHash: "hash"}
	if err := auth.NewUserRepository(db).Create(context.Background(), "", u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

type deletedAudit struct {
	at sql.NullTime
	by sql.NullString
}

func readDeleted(t *testing.T, db *sql.DB, table, id string) deletedAudit {
	t.Helper()
	var d deletedAudit
	err := db.QueryRow("SELECT deleted_at, deleted_by FROM "+table+" WHERE id = ?", id).Scan(&d.at, &d.by)
	if err != nil {
		t.Fatalf("row of %s must still exist: %v", table, err)
	}
	return d
}

func TestProjectCRUDAndAudit(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	owner := newUser(t, db, "o@example.com")
	editor := newUser(t, db, "e@example.com")
	repo := NewProjectRepository(db)

	p := &Project{OwnerID: owner.ID, Name: "one"}
	if err := repo.Create(ctx, owner.ID, p); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, owner.ID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "one" || got.CreatedBy != owner.ID || got.UpdatedBy != owner.ID || got.CreatedAt.IsZero() {
		t.Fatalf("unexpected project: %+v", got)
	}

	p.Name = "two"
	if err := repo.Update(ctx, editor.ID, p); err != nil {
		t.Fatal(err)
	}
	got, _ = repo.Get(ctx, owner.ID, p.ID)
	if got.Name != "two" || got.UpdatedBy != editor.ID || got.CreatedBy != owner.ID {
		t.Fatalf("update audit wrong: %+v", got)
	}

	list, err := repo.ListByOwner(ctx, owner.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListByOwner = %v, %v", list, err)
	}
	if list, _ = repo.ListByOwner(ctx, editor.ID); len(list) != 0 {
		t.Fatalf("other owner should see none, got %v", list)
	}
}

func TestProjectSoftDeleteHidesRow(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	owner := newUser(t, db, "o@example.com")
	repo := NewProjectRepository(db)
	p := &Project{OwnerID: owner.ID, Name: "one"}
	if err := repo.Create(ctx, owner.ID, p); err != nil {
		t.Fatal(err)
	}
	if err := repo.SoftDelete(ctx, owner.ID, owner.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, owner.ID, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if list, _ := repo.ListByOwner(ctx, owner.ID); len(list) != 0 {
		t.Fatalf("deleted project listed: %v", list)
	}
	if d := readDeleted(t, db, "projects", p.ID); !d.at.Valid || d.by.String != owner.ID {
		t.Fatalf("deleted audit not filled: %+v", d)
	}
	if err := repo.SoftDelete(ctx, owner.ID, owner.ID, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete want ErrNotFound, got %v", err)
	}
	if err := repo.Update(ctx, owner.ID, p); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update deleted want ErrNotFound, got %v", err)
	}
}

func TestProjectSoftDeleteCascades(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	owner := newUser(t, db, "o@example.com")
	member := newUser(t, db, "m@example.com")
	actor := newUser(t, db, "a@example.com")
	projects := NewProjectRepository(db)
	members := NewProjectMemberRepository(db)
	rules := rule.NewRuleRepository(db)

	p := &Project{OwnerID: owner.ID, Name: "one"}
	if err := projects.Create(ctx, owner.ID, p); err != nil {
		t.Fatal(err)
	}
	other := &Project{OwnerID: owner.ID, Name: "other"}
	if err := projects.Create(ctx, owner.ID, other); err != nil {
		t.Fatal(err)
	}

	r1 := &rule.Rule{ProjectID: p.ID, Method: "GET", Path: "/a", ResponseStatus: 200, Enabled: true}
	r2 := &rule.Rule{ProjectID: p.ID, Method: "POST", Path: "/b", ResponseStatus: 201}
	rOther := &rule.Rule{ProjectID: other.ID, Method: "GET", Path: "/c", ResponseStatus: 200, Enabled: true}
	for _, r := range []*rule.Rule{r1, r2, rOther} {
		if err := rules.Create(ctx, owner.ID, r); err != nil {
			t.Fatal(err)
		}
	}
	m := &Member{ProjectID: p.ID, UserID: member.ID}
	if err := members.Create(ctx, owner.ID, m); err != nil {
		t.Fatal(err)
	}

	logID := store.NewID()
	_, err := db.Exec("INSERT INTO request_logs (id, project_id, method, path, status, headers, body, duration_ms, rule_matched, logged_at) "+
		"VALUES (?, ?, 'GET', '/a', 200, '{}', '', 5, ?, ?)", logID, p.ID, true, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	if err := projects.SoftDelete(ctx, actor.ID, owner.ID, p.ID); err != nil {
		t.Fatal(err)
	}

	pd := readDeleted(t, db, "projects", p.ID)
	if !pd.at.Valid || pd.by.String != actor.ID {
		t.Fatalf("project deleted audit: %+v", pd)
	}
	for _, c := range []struct{ table, id string }{{"rules", r1.ID}, {"rules", r2.ID}, {"project_members", m.ID}} {
		d := readDeleted(t, db, c.table, c.id)
		if !d.at.Valid || !d.at.Time.Equal(pd.at.Time) || d.by.String != actor.ID {
			t.Fatalf("%s %s deleted audit %+v differs from project %+v", c.table, c.id, d, pd)
		}
	}

	// Rules of another project are untouched.
	if d := readDeleted(t, db, "rules", rOther.ID); d.at.Valid {
		t.Fatalf("other project's rule was deleted: %+v", d)
	}

	// Reads hide the deleted rows.
	if list, err := rules.ListByProject(ctx, p.ID, nil); err != nil || len(list) != 0 {
		t.Fatalf("rules ListByProject = %v, %v", list, err)
	}
	if list, err := members.ListByProject(ctx, p.ID); err != nil || len(list) != 0 {
		t.Fatalf("members ListByProject = %v, %v", list, err)
	}

	// request_logs is untouched.
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM request_logs WHERE id = ?", logID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("request log should remain: n=%d err=%v", n, err)
	}
}

func TestProjectSoftDeleteKeepsEarlierDeletedRule(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	owner := newUser(t, db, "o@example.com")
	actor := newUser(t, db, "a@example.com")
	projects := NewProjectRepository(db)
	rules := rule.NewRuleRepository(db)

	p := &Project{OwnerID: owner.ID, Name: "one"}
	if err := projects.Create(ctx, owner.ID, p); err != nil {
		t.Fatal(err)
	}
	r := &rule.Rule{ProjectID: p.ID, Method: "GET", Path: "/a", ResponseStatus: 200}
	if err := rules.Create(ctx, owner.ID, r); err != nil {
		t.Fatal(err)
	}
	if err := rules.SoftDelete(ctx, owner.ID, r.ID); err != nil {
		t.Fatal(err)
	}
	before := readDeleted(t, db, "rules", r.ID)
	if err := projects.SoftDelete(ctx, actor.ID, owner.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	after := readDeleted(t, db, "rules", r.ID)
	if !after.at.Time.Equal(before.at.Time) || after.by.String != owner.ID {
		t.Fatalf("already-deleted rule was overwritten: before %+v after %+v", before, after)
	}
}

func TestMemberCreateListSoftDelete(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	owner := newUser(t, db, "o@example.com")
	other := newUser(t, db, "m@example.com")
	p := &Project{OwnerID: owner.ID, Name: "one"}
	if err := NewProjectRepository(db).Create(ctx, owner.ID, p); err != nil {
		t.Fatal(err)
	}
	repo := NewProjectMemberRepository(db)
	m := &Member{ProjectID: p.ID, UserID: other.ID}
	if err := repo.Create(ctx, owner.ID, m); err != nil {
		t.Fatal(err)
	}
	list, err := repo.ListByProject(ctx, p.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListByProject = %v, %v", list, err)
	}
	if list[0].UserID != other.ID || list[0].CreatedBy != owner.ID || list[0].UpdatedBy != owner.ID {
		t.Fatalf("unexpected member: %+v", list[0])
	}
	if err := repo.SoftDelete(ctx, owner.ID, m.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ = repo.ListByProject(ctx, p.ID); len(list) != 0 {
		t.Fatalf("deleted member listed: %v", list)
	}
	if d := readDeleted(t, db, "project_members", m.ID); !d.at.Valid || d.by.String != owner.ID {
		t.Fatalf("deleted audit not filled: %+v", d)
	}
}
