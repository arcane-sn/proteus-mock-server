package auth

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

func newUser(t *testing.T, repo *UserRepository, email string) *User {
	t.Helper()
	u := &User{Email: email, Name: "Name", PasswordHash: "hash"}
	if err := repo.Create(context.Background(), "", u); err != nil {
		t.Fatalf("create user %s: %v", email, err)
	}
	return u
}

func TestCreateRejectsDuplicateEmail(t *testing.T) {
	repo := NewUserRepository(store.OpenTest(t))
	newUser(t, repo, "a@example.com")
	err := repo.Create(context.Background(), "", &User{Email: "a@example.com", Name: "B", PasswordHash: "h"})
	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("want ErrEmailTaken, got %v", err)
	}
}

func TestCreateReusesSoftDeletedEmail(t *testing.T) {
	ctx := context.Background()
	repo := NewUserRepository(store.OpenTest(t))
	old := newUser(t, repo, "a@example.com")
	if err := repo.SoftDelete(ctx, old.ID, old.ID); err != nil {
		t.Fatal(err)
	}
	fresh := newUser(t, repo, "a@example.com")
	if fresh.ID == old.ID {
		t.Fatal("expected a new id")
	}
	got, err := repo.GetByEmail(ctx, "a@example.com")
	if err != nil || got.ID != fresh.ID {
		t.Fatalf("GetByEmail = %+v, %v", got, err)
	}
}

func TestCreateFillsAuditColumns(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	repo := NewUserRepository(db)

	self := newUser(t, repo, "self@example.com")
	if self.CreatedBy != self.ID || self.UpdatedBy != self.ID {
		t.Fatalf("self-registration actor should be own id: %+v", self)
	}

	admin := newUser(t, repo, "admin@example.com")
	u := &User{Email: "x@example.com", Name: "X", PasswordHash: "h"}
	if err := repo.Create(ctx, admin.ID, u); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CreatedBy != admin.ID || got.UpdatedBy != admin.ID || got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Fatalf("audit not filled: %+v", got)
	}

	got.Name = "Renamed"
	if err := repo.Update(ctx, self.ID, got); err != nil {
		t.Fatal(err)
	}
	after, _ := repo.GetByID(ctx, u.ID)
	if after.Name != "Renamed" || after.UpdatedBy != self.ID || after.CreatedBy != admin.ID {
		t.Fatalf("update audit wrong: %+v", after)
	}
	if after.UpdatedAt.Before(after.CreatedAt) {
		t.Fatal("updated_at before created_at")
	}
}

func TestUpdateRejectsTakenEmail(t *testing.T) {
	repo := NewUserRepository(store.OpenTest(t))
	newUser(t, repo, "a@example.com")
	b := newUser(t, repo, "b@example.com")
	b.Email = "a@example.com"
	if err := repo.Update(context.Background(), b.ID, b); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("want ErrEmailTaken, got %v", err)
	}
}

func TestSoftDeleteHidesUserButKeepsRow(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	repo := NewUserRepository(db)
	actor := newUser(t, repo, "actor@example.com")
	u := newUser(t, repo, "a@example.com")

	if err := repo.SoftDelete(ctx, actor.ID, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetByID(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByID want ErrNotFound, got %v", err)
	}
	if _, err := repo.GetByEmail(ctx, "a@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByEmail want ErrNotFound, got %v", err)
	}
	if err := repo.SoftDelete(ctx, actor.ID, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete want ErrNotFound, got %v", err)
	}

	var deletedAt sql.NullTime
	var deletedBy sql.NullString
	err := db.QueryRow("SELECT deleted_at, deleted_by FROM users WHERE id = ?", u.ID).Scan(&deletedAt, &deletedBy)
	if err != nil {
		t.Fatalf("row should remain: %v", err)
	}
	if !deletedAt.Valid || deletedBy.String != actor.ID {
		t.Fatalf("deleted audit wrong: %+v %+v", deletedAt, deletedBy)
	}
}

func TestRefreshTokenLifecycle(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	users := NewUserRepository(db)
	repo := NewRefreshTokenRepository(db)
	u := newUser(t, users, "a@example.com")

	tok := &RefreshToken{UserID: u.ID, TokenHash: "h1", ExpiresAt: time.Now().Add(time.Hour)}
	if err := repo.Create(ctx, u.ID, tok); err != nil {
		t.Fatal(err)
	}
	got, err := repo.FindByTokenHash(ctx, "h1")
	if err != nil || got.ID != tok.ID || got.CreatedBy != u.ID || got.RevokedAt != nil {
		t.Fatalf("find = %+v, %v", got, err)
	}

	if err := repo.Revoke(ctx, u.ID, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.FindByTokenHash(ctx, "h1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked token should be hidden, got %v", err)
	}

	tok2 := &RefreshToken{UserID: u.ID, TokenHash: "h2", ExpiresAt: time.Now().Add(time.Hour)}
	if err := repo.Create(ctx, u.ID, tok2); err != nil {
		t.Fatal(err)
	}
	if err := repo.SoftDelete(ctx, u.ID, tok2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.FindByTokenHash(ctx, "h2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted token should be hidden, got %v", err)
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM refresh_tokens").Scan(&n); err != nil || n != 2 {
		t.Fatalf("rows should remain: n=%d err=%v", n, err)
	}
}
