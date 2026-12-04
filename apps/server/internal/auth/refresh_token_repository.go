package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

// RefreshToken is a row of the refresh_tokens table.
type RefreshToken struct {
	ID        string
	UserID    string
	TokenHash string
	FamilyID  string
	ExpiresAt time.Time
	RevokedAt *time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
	CreatedBy string
	UpdatedAt time.Time
	UpdatedBy string
}

// RefreshTokenRepository is the only place that runs SQL on refresh_tokens.
type RefreshTokenRepository struct {
	db *sql.DB
}

// NewRefreshTokenRepository returns a RefreshTokenRepository on db.
func NewRefreshTokenRepository(db *sql.DB) *RefreshTokenRepository {
	return &RefreshTokenRepository{db: db}
}

// Create inserts t with a new UUID; actorID fills created_* and updated_*.
// When t.FamilyID is empty a new family is started.
func (r *RefreshTokenRepository) Create(ctx context.Context, actorID string, t *RefreshToken) error {
	return insertRefreshToken(ctx, r.db, actorID, t)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func insertRefreshToken(ctx context.Context, db execer, actorID string, t *RefreshToken) error {
	id := store.NewID()
	if t.FamilyID == "" {
		t.FamilyID = store.NewID()
	}
	now := time.Now().UTC()
	_, err := db.ExecContext(ctx,
		"INSERT INTO refresh_tokens (id, user_id, token_hash, family_id, expires_at, created_at, created_by, updated_at, updated_by) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, t.UserID, t.TokenHash, t.FamilyID, t.ExpiresAt.UTC(), now, actorID, now, actorID)
	if err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}
	t.ID, t.CreatedAt, t.CreatedBy, t.UpdatedAt, t.UpdatedBy = id, now, actorID, now, actorID
	return nil
}

const refreshTokenColumns = "id, user_id, token_hash, family_id, expires_at, revoked_at, used_at, " +
	"created_at, created_by, updated_at, updated_by"

func (r *RefreshTokenRepository) find(ctx context.Context, where string, tokenHash string) (*RefreshToken, error) {
	var (
		t       RefreshToken
		revoked sql.NullTime
		used    sql.NullTime
	)
	err := r.db.QueryRowContext(ctx,
		"SELECT "+refreshTokenColumns+" FROM refresh_tokens WHERE token_hash = ? AND deleted_at IS NULL"+where,
		tokenHash).Scan(&t.ID, &t.UserID, &t.TokenHash, &t.FamilyID, &t.ExpiresAt, &revoked, &used,
		&t.CreatedAt, &t.CreatedBy, &t.UpdatedAt, &t.UpdatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find refresh token: %w", err)
	}
	if revoked.Valid {
		t.RevokedAt = &revoked.Time
	}
	if used.Valid {
		t.UsedAt = &used.Time
	}
	return &t, nil
}

// FindByTokenHash returns the token that is not deleted and not revoked, or ErrNotFound.
// Expiry is left to the caller.
func (r *RefreshTokenRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*RefreshToken, error) {
	return r.find(ctx, " AND revoked_at IS NULL", tokenHash)
}

// LookupByTokenHash returns the not-deleted token even when it is revoked or already
// used, so the caller can detect reuse of a rotated token. It returns ErrNotFound if none.
func (r *RefreshTokenRepository) LookupByTokenHash(ctx context.Context, tokenHash string) (*RefreshToken, error) {
	return r.find(ctx, "", tokenHash)
}

// Rotate marks the token old as used and inserts next in the same family, in one
// transaction. It returns ErrNotFound if old is already used, revoked or deleted.
func (r *RefreshTokenRepository) Rotate(ctx context.Context, actorID string, old *RefreshToken, next *RefreshToken) error {
	return store.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		now := time.Now().UTC()
		res, err := tx.ExecContext(ctx,
			"UPDATE refresh_tokens SET used_at = ?, updated_at = ?, updated_by = ? "+
				"WHERE id = ? AND deleted_at IS NULL AND revoked_at IS NULL AND used_at IS NULL",
			now, now, actorID, old.ID)
		if err != nil {
			return fmt.Errorf("mark refresh token used: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}
		next.UserID, next.FamilyID = old.UserID, old.FamilyID
		return insertRefreshToken(ctx, tx, actorID, next)
	})
}

// RevokeFamily sets revoked_at on every not-revoked token of the family.
func (r *RefreshTokenRepository) RevokeFamily(ctx context.Context, actorID, familyID string) error {
	now := time.Now().UTC()
	_, err := r.db.ExecContext(ctx,
		"UPDATE refresh_tokens SET revoked_at = ?, updated_at = ?, updated_by = ? "+
			"WHERE family_id = ? AND deleted_at IS NULL AND revoked_at IS NULL",
		now, now, actorID, familyID)
	if err != nil {
		return fmt.Errorf("revoke refresh token family: %w", err)
	}
	return nil
}

// Revoke sets revoked_at (and updated_*) on a not-deleted, not-revoked token.
func (r *RefreshTokenRepository) Revoke(ctx context.Context, actorID, id string) error {
	now := time.Now().UTC()
	return r.exec(ctx, "revoke refresh token",
		"UPDATE refresh_tokens SET revoked_at = ?, updated_at = ?, updated_by = ? "+
			"WHERE id = ? AND deleted_at IS NULL AND revoked_at IS NULL",
		now, now, actorID, id)
}

// SoftDelete fills deleted_at/deleted_by (and updated_*); the row stays.
func (r *RefreshTokenRepository) SoftDelete(ctx context.Context, actorID, id string) error {
	now := time.Now().UTC()
	return r.exec(ctx, "soft delete refresh token",
		"UPDATE refresh_tokens SET deleted_at = ?, deleted_by = ?, updated_at = ?, updated_by = ? "+
			"WHERE id = ? AND deleted_at IS NULL",
		now, actorID, now, actorID, id)
}

func (r *RefreshTokenRepository) exec(ctx context.Context, what, query string, args ...any) error {
	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
