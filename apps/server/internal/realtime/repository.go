package realtime

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

// ErrNotFound is returned when no not-deleted channel matches.
var ErrNotFound = errors.New("not found")

// ErrDuplicatePath is returned when a project already has a channel on that path.
var ErrDuplicatePath = errors.New("a channel with this path already exists")

// Channel is a row of the channels table.
type Channel struct {
	ID          string
	ProjectID   string
	Name        string
	Path        string
	Description string
	Enabled     bool
	CreatedAt   time.Time
	CreatedBy   string
	UpdatedAt   time.Time
	UpdatedBy   string
}

// Repository is the only place that runs SQL on channels.
type Repository struct {
	db *sql.DB
}

// NewRepository returns a Repository on db.
func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

const channelColumns = "id, project_id, name, path, description, enabled, created_at, created_by, updated_at, updated_by"

type scanner interface{ Scan(dest ...any) error }

func scanChannel(s scanner) (*Channel, error) {
	var c Channel
	err := s.Scan(&c.ID, &c.ProjectID, &c.Name, &c.Path, &c.Description, &c.Enabled,
		&c.CreatedAt, &c.CreatedBy, &c.UpdatedAt, &c.UpdatedBy)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func mapUnique(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrDuplicatePath
	}
	return err
}

// Create inserts c with a new id.
func (r *Repository) Create(ctx context.Context, actorID string, c *Channel) error {
	id := store.NewID()
	now := time.Now().UTC()
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO channels ("+channelColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, c.ProjectID, c.Name, c.Path, c.Description, c.Enabled, now, actorID, now, actorID)
	if err != nil {
		if err = mapUnique(err); errors.Is(err, ErrDuplicatePath) {
			return err
		}
		return fmt.Errorf("insert channel: %w", err)
	}
	c.ID, c.CreatedAt, c.CreatedBy, c.UpdatedAt, c.UpdatedBy = id, now, actorID, now, actorID
	return nil
}

// Get returns the not-deleted channel with id, or ErrNotFound.
func (r *Repository) Get(ctx context.Context, id string) (*Channel, error) {
	c, err := scanChannel(r.db.QueryRowContext(ctx,
		"SELECT "+channelColumns+" FROM channels WHERE id = ? AND deleted_at IS NULL", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// FindEnabledByPath returns the enabled channel of projectID on path, or ErrNotFound.
func (r *Repository) FindEnabledByPath(ctx context.Context, projectID, path string) (*Channel, error) {
	c, err := scanChannel(r.db.QueryRowContext(ctx,
		"SELECT "+channelColumns+" FROM channels WHERE project_id = ? AND path = ? AND enabled = ? AND deleted_at IS NULL",
		projectID, path, true))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// ListByProject returns the not-deleted channels of projectID, oldest first.
func (r *Repository) ListByProject(ctx context.Context, projectID string) ([]*Channel, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+channelColumns+" FROM channels WHERE project_id = ? AND deleted_at IS NULL ORDER BY created_at, id", projectID)
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	defer rows.Close()
	var out []*Channel
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Update changes the editable fields of c.
func (r *Repository) Update(ctx context.Context, actorID string, c *Channel) error {
	now := time.Now().UTC()
	res, err := r.db.ExecContext(ctx,
		"UPDATE channels SET name = ?, path = ?, description = ?, enabled = ?, updated_at = ?, updated_by = ? "+
			"WHERE id = ? AND deleted_at IS NULL",
		c.Name, c.Path, c.Description, c.Enabled, now, actorID, c.ID)
	if err != nil {
		if err = mapUnique(err); errors.Is(err, ErrDuplicatePath) {
			return err
		}
		return fmt.Errorf("update channel: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	c.UpdatedAt, c.UpdatedBy = now, actorID
	return nil
}

// SoftDelete fills deleted_at/deleted_by; the row stays.
func (r *Repository) SoftDelete(ctx context.Context, actorID, id string) error {
	now := time.Now().UTC()
	res, err := r.db.ExecContext(ctx,
		"UPDATE channels SET deleted_at = ?, deleted_by = ?, updated_at = ?, updated_by = ? WHERE id = ? AND deleted_at IS NULL",
		now, actorID, now, actorID, id)
	if err != nil {
		return fmt.Errorf("soft delete channel: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
