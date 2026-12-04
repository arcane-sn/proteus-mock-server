package project

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

// Member is a row of the project_members table.
type Member struct {
	ID        string
	ProjectID string
	UserID    string
	CreatedAt time.Time
	CreatedBy string
	UpdatedAt time.Time
	UpdatedBy string
}

// ProjectMemberRepository is the only place that runs SQL on project_members.
type ProjectMemberRepository struct {
	db *sql.DB
}

// NewProjectMemberRepository returns a ProjectMemberRepository on db.
func NewProjectMemberRepository(db *sql.DB) *ProjectMemberRepository {
	return &ProjectMemberRepository{db: db}
}

// Create inserts m with a new UUID and fills created_* and updated_* with actorID.
func (r *ProjectMemberRepository) Create(ctx context.Context, actorID string, m *Member) error {
	id := store.NewID()
	now := time.Now().UTC()
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO project_members (id, project_id, user_id, created_at, created_by, updated_at, updated_by) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?)",
		id, m.ProjectID, m.UserID, now, actorID, now, actorID)
	if err != nil {
		return fmt.Errorf("insert project member: %w", err)
	}
	m.ID, m.CreatedAt, m.CreatedBy, m.UpdatedAt, m.UpdatedBy = id, now, actorID, now, actorID
	return nil
}

// ListByProject returns the not-deleted members of projectID, oldest first.
func (r *ProjectMemberRepository) ListByProject(ctx context.Context, projectID string) ([]*Member, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, project_id, user_id, created_at, created_by, updated_at, updated_by "+
			"FROM project_members WHERE project_id = ? AND deleted_at IS NULL ORDER BY created_at, id", projectID)
	if err != nil {
		return nil, fmt.Errorf("list project members: %w", err)
	}
	defer rows.Close()
	var out []*Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.UserID, &m.CreatedAt, &m.CreatedBy, &m.UpdatedAt, &m.UpdatedBy); err != nil {
			return nil, err
		}
		out = append(out, &m)
	}
	return out, rows.Err()
}

// SoftDelete fills deleted_at/deleted_by (and updated_*); the row stays.
func (r *ProjectMemberRepository) SoftDelete(ctx context.Context, actorID, id string) error {
	now := time.Now().UTC()
	res, err := r.db.ExecContext(ctx,
		"UPDATE project_members SET deleted_at = ?, deleted_by = ?, updated_at = ?, updated_by = ? "+
			"WHERE id = ? AND deleted_at IS NULL",
		now, actorID, now, actorID, id)
	if err != nil {
		return fmt.Errorf("soft delete project member: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrUnknownUser is returned by AddByEmail when no not-deleted user has that email.
var ErrUnknownUser = errors.New("unknown user")

// ErrAlreadyMember is returned by AddByEmail when the user already has access.
var ErrAlreadyMember = errors.New("already a member")

// MemberUser is a member joined with its user row.
type MemberUser struct {
	MemberID string
	UserID   string
	Email    string
	Name     string
	Role     string // "owner" or "member"
}

// ListUsers returns the owner first, then the members of projectID.
func (r *ProjectMemberRepository) ListUsers(ctx context.Context, projectID string) ([]MemberUser, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT '', u.id, u.email, u.name, 'owner' FROM projects p JOIN users u ON u.id = p.owner_id "+
			"WHERE p.id = ? AND p.deleted_at IS NULL "+
			"UNION ALL "+
			"SELECT m.id, u.id, u.email, u.name, 'member' FROM project_members m JOIN users u ON u.id = m.user_id "+
			"WHERE m.project_id = ? AND m.deleted_at IS NULL AND u.deleted_at IS NULL",
		projectID, projectID)
	if err != nil {
		return nil, fmt.Errorf("list project users: %w", err)
	}
	defer rows.Close()
	var out []MemberUser
	for rows.Next() {
		var m MemberUser
		if err := rows.Scan(&m.MemberID, &m.UserID, &m.Email, &m.Name, &m.Role); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AddByEmail makes the user with email (case-insensitive) a member of projectID.
func (r *ProjectMemberRepository) AddByEmail(ctx context.Context, actorID, projectID, email string) (*MemberUser, error) {
	var u MemberUser
	err := r.db.QueryRowContext(ctx,
		"SELECT id, email, name FROM users WHERE lower(email) = lower(?) AND deleted_at IS NULL", email).
		Scan(&u.UserID, &u.Email, &u.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnknownUser
	}
	if err != nil {
		return nil, fmt.Errorf("find user: %w", err)
	}
	existing, err := r.ListUsers(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, e := range existing {
		if e.UserID == u.UserID {
			return nil, ErrAlreadyMember
		}
	}
	m := &Member{ProjectID: projectID, UserID: u.UserID}
	if err := r.Create(ctx, actorID, m); err != nil {
		return nil, err
	}
	u.MemberID, u.Role = m.ID, "member"
	return &u, nil
}

// RemoveUser soft-deletes the membership of userID in projectID.
func (r *ProjectMemberRepository) RemoveUser(ctx context.Context, actorID, projectID, userID string) error {
	now := time.Now().UTC()
	res, err := r.db.ExecContext(ctx,
		"UPDATE project_members SET deleted_at = ?, deleted_by = ?, updated_at = ?, updated_by = ? "+
			"WHERE project_id = ? AND user_id = ? AND deleted_at IS NULL",
		now, actorID, now, actorID, projectID, userID)
	if err != nil {
		return fmt.Errorf("remove project member: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
