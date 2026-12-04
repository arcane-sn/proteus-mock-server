// Package project holds the repositories for projects and project_members.
// Only repositories run SQL on these tables.
//
// SQL note: placeholders are written as "?" (SQLite). Postgres uses $1, $2, ...;
// when moving to Postgres, rebind through one helper instead of editing each query.
package project

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

// ErrNotFound is returned when no not-deleted row matches.
var ErrNotFound = errors.New("not found")

// Project is a row of the projects table.
type Project struct {
	ID        string
	OwnerID   string
	Name      string
	ProxyURL  string // passthrough base URL for unmatched mock requests; empty = off
	CreatedAt time.Time
	CreatedBy string
	UpdatedAt time.Time
	UpdatedBy string
}

// ProjectRepository is the only place that runs SQL on projects.
type ProjectRepository struct {
	db *sql.DB
}

// NewProjectRepository returns a ProjectRepository on db.
func NewProjectRepository(db *sql.DB) *ProjectRepository {
	return &ProjectRepository{db: db}
}

const projectColumns = "id, owner_id, name, proxy_url, created_at, created_by, updated_at, updated_by"

type scanner interface {
	Scan(dest ...any) error
}

func scanProject(s scanner) (*Project, error) {
	var p Project
	if err := s.Scan(&p.ID, &p.OwnerID, &p.Name, &p.ProxyURL, &p.CreatedAt, &p.CreatedBy, &p.UpdatedAt, &p.UpdatedBy); err != nil {
		return nil, err
	}
	return &p, nil
}

// Create inserts p with a new UUID and fills created_* and updated_* with actorID.
// The generated id and timestamps are set on p.
func (r *ProjectRepository) Create(ctx context.Context, actorID string, p *Project) error {
	id := store.NewID()
	now := time.Now().UTC()
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO projects (id, owner_id, name, proxy_url, created_at, created_by, updated_at, updated_by) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		id, p.OwnerID, p.Name, p.ProxyURL, now, actorID, now, actorID)
	if err != nil {
		return fmt.Errorf("insert project: %w", err)
	}
	p.ID, p.CreatedAt, p.CreatedBy, p.UpdatedAt, p.UpdatedBy = id, now, actorID, now, actorID
	return nil
}

// Get returns the not-deleted project with id owned by ownerID, or ErrNotFound
// (other users' projects behave as not found).
func (r *ProjectRepository) Get(ctx context.Context, ownerID, id string) (*Project, error) {
	p, err := scanProject(r.db.QueryRowContext(ctx,
		"SELECT "+projectColumns+" FROM projects WHERE id = ? AND owner_id = ? AND deleted_at IS NULL", id, ownerID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

// ProxyURL returns the proxy URL of the not-deleted project id ("" when unset or unknown).
func (r *ProjectRepository) ProxyURL(ctx context.Context, id string) (string, error) {
	var u string
	err := r.db.QueryRowContext(ctx, "SELECT proxy_url FROM projects WHERE id = ? AND deleted_at IS NULL", id).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return u, err
}

// Owns reports whether userID may access the not-deleted project id: as its
// owner or as a member. Despite the name it is the access check used by the
// rule, log and import handlers; owner-only operations use IsOwner.
func (r *ProjectRepository) Owns(ctx context.Context, userID, id string) (bool, error) {
	role, err := r.Role(ctx, userID, id)
	return role != "", err
}

// IsOwner reports whether ownerID owns the not-deleted project id.
func (r *ProjectRepository) IsOwner(ctx context.Context, ownerID, id string) (bool, error) {
	_, err := r.Get(ctx, ownerID, id)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// Role returns "owner", "member" or "" (no access) for userID on project id.
func (r *ProjectRepository) Role(ctx context.Context, userID, id string) (string, error) {
	var role string
	err := r.db.QueryRowContext(ctx,
		"SELECT CASE WHEN p.owner_id = ? THEN 'owner' ELSE 'member' END FROM projects p "+
			"WHERE p.id = ? AND p.deleted_at IS NULL AND (p.owner_id = ? OR EXISTS ("+
			"SELECT 1 FROM project_members m WHERE m.project_id = p.id AND m.user_id = ? AND m.deleted_at IS NULL))",
		userID, id, userID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return role, err
}

// GetAccessible returns the project when userID owns it or is a member, with the role.
func (r *ProjectRepository) GetAccessible(ctx context.Context, userID, id string) (*Project, string, error) {
	role, err := r.Role(ctx, userID, id)
	if err != nil {
		return nil, "", err
	}
	if role == "" {
		return nil, "", ErrNotFound
	}
	p, err := scanProject(r.db.QueryRowContext(ctx,
		"SELECT "+projectColumns+" FROM projects WHERE id = ? AND deleted_at IS NULL", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	return p, role, err
}

// ListForUser returns the projects userID owns or is a member of, oldest first,
// with the role of userID on each.
func (r *ProjectRepository) ListForUser(ctx context.Context, userID string) ([]*Project, []string, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+projectColumns+", CASE WHEN owner_id = ? THEN 'owner' ELSE 'member' END FROM projects "+
			"WHERE deleted_at IS NULL AND (owner_id = ? OR id IN ("+
			"SELECT project_id FROM project_members WHERE user_id = ? AND deleted_at IS NULL)) ORDER BY created_at, id",
		userID, userID, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()
	var ps []*Project
	var roles []string
	for rows.Next() {
		var p Project
		var role string
		if err := rows.Scan(&p.ID, &p.OwnerID, &p.Name, &p.ProxyURL, &p.CreatedAt, &p.CreatedBy, &p.UpdatedAt, &p.UpdatedBy, &role); err != nil {
			return nil, nil, err
		}
		ps = append(ps, &p)
		roles = append(roles, role)
	}
	return ps, roles, rows.Err()
}

// ListByOwner returns the not-deleted projects of ownerID, oldest first.
func (r *ProjectRepository) ListByOwner(ctx context.Context, ownerID string) ([]*Project, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+projectColumns+" FROM projects WHERE owner_id = ? AND deleted_at IS NULL ORDER BY created_at, id", ownerID)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()
	var out []*Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Update changes the name of p and sets updated_at/updated_by. Only a project
// owned by p.OwnerID is updated; otherwise it returns ErrNotFound.
func (r *ProjectRepository) Update(ctx context.Context, actorID string, p *Project) error {
	now := time.Now().UTC()
	res, err := r.db.ExecContext(ctx,
		"UPDATE projects SET name = ?, proxy_url = ?, updated_at = ?, updated_by = ? WHERE id = ? AND owner_id = ? AND deleted_at IS NULL",
		p.Name, p.ProxyURL, now, actorID, p.ID, p.OwnerID)
	if err != nil {
		return fmt.Errorf("update project: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	p.UpdatedAt, p.UpdatedBy = now, actorID
	return nil
}

// SoftDelete soft-deletes the project and, in the same transaction, its rules and
// project_members with the same deleted_at and deleted_by. request_logs is not touched.
// Only a project owned by ownerID is deleted; otherwise it returns ErrNotFound.
func (r *ProjectRepository) SoftDelete(ctx context.Context, actorID, ownerID, projectID string) error {
	return store.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		now := time.Now().UTC()
		res, err := tx.ExecContext(ctx,
			"UPDATE projects SET deleted_at = ?, deleted_by = ?, updated_at = ?, updated_by = ? "+
				"WHERE id = ? AND owner_id = ? AND deleted_at IS NULL",
			now, actorID, now, actorID, projectID, ownerID)
		if err != nil {
			return fmt.Errorf("soft delete project: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}
		for _, table := range []string{"rules", "project_members"} {
			_, err := tx.ExecContext(ctx,
				"UPDATE "+table+" SET deleted_at = ?, deleted_by = ?, updated_at = ?, updated_by = ? "+
					"WHERE project_id = ? AND deleted_at IS NULL",
				now, actorID, now, actorID, projectID)
			if err != nil {
				return fmt.Errorf("soft delete %s of project: %w", table, err)
			}
		}
		return nil
	})
}
