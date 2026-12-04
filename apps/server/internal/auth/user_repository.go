// Package auth holds the repositories (and later the service) for users and refresh tokens.
// Only repositories in this package run SQL for the users and refresh_tokens tables.
//
// SQL note: placeholders are written as "?" (SQLite). Postgres uses $1, $2, ...;
// when moving to Postgres, rebind through one helper instead of editing each query.
package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

var (
	// ErrEmailTaken is returned when a not-deleted user already has the email.
	ErrEmailTaken = errors.New("email already taken")
	// ErrSignupClosed is returned when registration is closed and a user already exists.
	ErrSignupClosed = errors.New("signup is closed")
	// ErrNotFound is returned when no not-deleted row matches.
	ErrNotFound = errors.New("not found")
)

// Roles a user can have.
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// User is a row of the users table.
type User struct {
	ID           string
	Email        string
	Name         string
	PasswordHash string
	Role         string
	CreatedAt    time.Time
	CreatedBy    string
	UpdatedAt    time.Time
	UpdatedBy    string
}

// UserRepository is the only place that runs SQL on users.
type UserRepository struct {
	db *sql.DB
}

// NewUserRepository returns a UserRepository on db.
func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

const userColumns = "id, email, name, password_hash, role, created_at, created_by, updated_at, updated_by"

func scanUser(row *sql.Row) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &u.CreatedAt, &u.CreatedBy, &u.UpdatedAt, &u.UpdatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// Create inserts u with a new UUID. The email check and the insert run in one
// transaction. actorID fills created_by and updated_by; when empty (self-registration)
// the new user's own id is used. The generated id and timestamps are set on u.
func (r *UserRepository) Create(ctx context.Context, actorID string, u *User) error {
	email, err := NormalizeEmail(u.Email)
	if err != nil {
		return err
	}
	if u.Role == "" {
		u.Role = RoleUser
	}
	if u.Role != RoleAdmin && u.Role != RoleUser {
		return fmt.Errorf("invalid role %q", u.Role)
	}
	u.Email = email
	return store.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		return insertUser(ctx, tx, actorID, u)
	})
}

// insertUser checks the email and inserts u inside tx. u.Email must be normalized.
func insertUser(ctx context.Context, tx *sql.Tx, actorID string, u *User) error {
	var existing string
	err := tx.QueryRowContext(ctx,
		"SELECT id FROM users WHERE email = ? AND deleted_at IS NULL", u.Email).Scan(&existing)
	if err == nil {
		return ErrEmailTaken
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check email: %w", err)
	}

	id := store.NewID()
	if actorID == "" {
		actorID = id
	}
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx,
		"INSERT INTO users (id, email, name, password_hash, role, created_at, created_by, updated_at, updated_by) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, u.Email, u.Name, u.PasswordHash, u.Role, now, actorID, now, actorID)
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}
	u.ID, u.CreatedAt, u.CreatedBy, u.UpdatedAt, u.UpdatedBy = id, now, actorID, now, actorID
	return nil
}

// Register creates a self-registered user in one transaction. When no user row
// exists yet, u becomes admin whatever signupOpen says. Otherwise u gets the
// role user, or ErrSignupClosed is returned when signupOpen is false. Any role
// set on u is ignored.
func (r *UserRepository) Register(ctx context.Context, signupOpen bool, u *User) error {
	email, err := NormalizeEmail(u.Email)
	if err != nil {
		return err
	}
	u.Email = email
	return store.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&count); err != nil {
			return fmt.Errorf("count users: %w", err)
		}
		switch {
		case count == 0:
			u.Role = RoleAdmin
		case signupOpen:
			u.Role = RoleUser
		default:
			return ErrSignupClosed
		}
		return insertUser(ctx, tx, "", u)
	})
}

// GetByID returns the not-deleted user with id, or ErrNotFound.
func (r *UserRepository) GetByID(ctx context.Context, id string) (*User, error) {
	return scanUser(r.db.QueryRowContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE id = ? AND deleted_at IS NULL", id))
}

// GetByEmail returns the not-deleted user with email, or ErrNotFound.
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	return scanUser(r.db.QueryRowContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE email = ? AND deleted_at IS NULL", email))
}

// Update changes email, name and password_hash of u and sets updated_at/updated_by.
// It returns ErrEmailTaken if another not-deleted user has the email, and ErrNotFound
// if u is missing or deleted.
func (r *UserRepository) Update(ctx context.Context, actorID string, u *User) error {
	email, err := NormalizeEmail(u.Email)
	if err != nil {
		return err
	}
	u.Email = email
	return store.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		var other string
		err := tx.QueryRowContext(ctx,
			"SELECT id FROM users WHERE email = ? AND id <> ? AND deleted_at IS NULL", u.Email, u.ID).Scan(&other)
		if err == nil {
			return ErrEmailTaken
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check email: %w", err)
		}

		now := time.Now().UTC()
		res, err := tx.ExecContext(ctx,
			"UPDATE users SET email = ?, name = ?, password_hash = ?, updated_at = ?, updated_by = ? "+
				"WHERE id = ? AND deleted_at IS NULL",
			u.Email, u.Name, u.PasswordHash, now, actorID, u.ID)
		if err != nil {
			return fmt.Errorf("update user: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}
		u.UpdatedAt, u.UpdatedBy = now, actorID
		return nil
	})
}

// SoftDelete fills deleted_at/deleted_by (and updated_*); the row stays.
func (r *UserRepository) SoftDelete(ctx context.Context, actorID, id string) error {
	now := time.Now().UTC()
	res, err := r.db.ExecContext(ctx,
		"UPDATE users SET deleted_at = ?, deleted_by = ?, updated_at = ?, updated_by = ? "+
			"WHERE id = ? AND deleted_at IS NULL",
		now, actorID, now, actorID, id)
	if err != nil {
		return fmt.Errorf("soft delete user: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
