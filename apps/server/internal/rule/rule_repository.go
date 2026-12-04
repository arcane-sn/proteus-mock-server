// Package rule holds the repository for mock rules.
// Only the repository runs SQL on the rules table.
//
// SQL note: placeholders are written as "?" (SQLite). Postgres uses $1, $2, ...;
// when moving to Postgres, rebind through one helper instead of editing each query.
package rule

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

// ErrNotFound is returned when no not-deleted row matches.
var ErrNotFound = errors.New("not found")

// Rule is a row of the rules table. ResponseHeaders is stored as JSON text.
type Rule struct {
	ID              string
	ProjectID       string
	Method          string
	Path            string
	ResponseStatus  int
	ResponseHeaders map[string]string
	ResponseBody    string
	Enabled         bool

	Priority         int
	QueryConditions  []Condition
	HeaderConditions []Condition
	BodyConditions   []BodyCondition
	DelayMs          int
	Fault            string
	ResponseMode     string
	Responses        []Response
	StateSet         map[string]string
	Dataset          json.RawMessage
	DatasetConfig    DatasetConfig
	DatasetSize      int

	CreatedAt time.Time
	CreatedBy string
	UpdatedAt time.Time
	UpdatedBy string
}

// Condition is a query or header condition (ops: equals, contains, exists, regex).
type Condition struct {
	Name  string `json:"name"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

// BodyCondition validates the request body (ops: contains, json_path_equals, regex).
type BodyCondition struct {
	Op    string `json:"op"`
	Path  string `json:"path,omitempty"`
	Value string `json:"value"`
}

// Response is one step of a sequence or cycle.
type Response struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	DelayMs int               `json:"delay_ms,omitempty"`
}

// RuleRepository is the only place that runs SQL on rules.
type RuleRepository struct {
	db *sql.DB
}

// NewRuleRepository returns a RuleRepository on db.
func NewRuleRepository(db *sql.DB) *RuleRepository {
	return &RuleRepository{db: db}
}

const ruleColumns = "id, project_id, method, path, response_status, response_headers, response_body, enabled, " +
	"priority, query_conditions, header_conditions, body_conditions, delay_ms, fault, response_mode, responses, state_set, " +
	"dataset, dataset_config, json_array_length(dataset), created_at, created_by, updated_at, updated_by"

type scanner interface {
	Scan(dest ...any) error
}

func scanRule(s scanner) (*Rule, error) {
	var r Rule
	var headers, qc, hc, bc, responses, stateSet, dataset, dsConfig string
	if err := s.Scan(&r.ID, &r.ProjectID, &r.Method, &r.Path, &r.ResponseStatus, &headers, &r.ResponseBody,
		&r.Enabled, &r.Priority, &qc, &hc, &bc, &r.DelayMs, &r.Fault, &r.ResponseMode, &responses, &stateSet,
		&dataset, &dsConfig, &r.DatasetSize, &r.CreatedAt, &r.CreatedBy, &r.UpdatedAt, &r.UpdatedBy); err != nil {
		return nil, err
	}
	for _, f := range []struct {
		name string
		src  string
		dst  any
	}{
		{"response_headers", headers, &r.ResponseHeaders}, {"query_conditions", qc, &r.QueryConditions},
		{"header_conditions", hc, &r.HeaderConditions}, {"body_conditions", bc, &r.BodyConditions},
		{"responses", responses, &r.Responses}, {"state_set", stateSet, &r.StateSet},
		{"dataset_config", dsConfig, &r.DatasetConfig},
	} {
		if err := json.Unmarshal([]byte(f.src), f.dst); err != nil {
			return nil, fmt.Errorf("decode %s: %w", f.name, err)
		}
	}
	r.Dataset = json.RawMessage(dataset)
	// Rules saved before newer config keys existed get their defaults here;
	// a config that fails range checks was rejected on save, so the error is moot.
	_ = r.DatasetConfig.normalize()
	return &r, nil
}

// encodeJSON encodes the JSON columns of r in column order: headers, query,
// header and body conditions, responses, state_set. Nil values become [] or {}.
func encodeJSON(r *Rule) ([8]string, error) {
	if r.ResponseHeaders == nil {
		r.ResponseHeaders = map[string]string{}
	}
	if r.StateSet == nil {
		r.StateSet = map[string]string{}
	}
	if r.QueryConditions == nil {
		r.QueryConditions = []Condition{}
	}
	if r.HeaderConditions == nil {
		r.HeaderConditions = []Condition{}
	}
	if r.BodyConditions == nil {
		r.BodyConditions = []BodyCondition{}
	}
	if r.Responses == nil {
		r.Responses = []Response{}
	}
	if len(r.Dataset) == 0 {
		r.Dataset = json.RawMessage("[]")
	}
	var out [8]string
	for i, v := range []any{r.ResponseHeaders, r.QueryConditions, r.HeaderConditions, r.BodyConditions, r.Responses, r.StateSet, r.Dataset, r.DatasetConfig} {
		b, err := json.Marshal(v)
		if err != nil {
			return out, fmt.Errorf("encode rule json: %w", err)
		}
		out[i] = string(b)
	}
	return out, nil
}

// Create inserts r with a new UUID and fills created_* and updated_* with actorID.
func (repo *RuleRepository) Create(ctx context.Context, actorID string, r *Rule) error {
	j, err := encodeJSON(r)
	if err != nil {
		return err
	}
	if r.ResponseMode == "" {
		r.ResponseMode = "single"
	}
	id := store.NewID()
	now := time.Now().UTC()
	_, err = repo.db.ExecContext(ctx,
		"INSERT INTO rules (id, project_id, method, path, response_status, response_headers, response_body, enabled, "+
			"priority, query_conditions, header_conditions, body_conditions, delay_ms, fault, response_mode, responses, state_set, "+
			"dataset, dataset_config, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, r.ProjectID, r.Method, r.Path, r.ResponseStatus, j[0], r.ResponseBody, r.Enabled,
		r.Priority, j[1], j[2], j[3], r.DelayMs, r.Fault, r.ResponseMode, j[4], j[5], j[6], j[7],
		now, actorID, now, actorID)
	if err != nil {
		return fmt.Errorf("insert rule: %w", err)
	}
	r.ID, r.CreatedAt, r.CreatedBy, r.UpdatedAt, r.UpdatedBy = id, now, actorID, now, actorID
	return nil
}

// Get returns the not-deleted rule with id, or ErrNotFound.
func (repo *RuleRepository) Get(ctx context.Context, id string) (*Rule, error) {
	r, err := scanRule(repo.db.QueryRowContext(ctx,
		"SELECT "+ruleColumns+" FROM rules WHERE id = ? AND deleted_at IS NULL", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

// ListByProject returns the not-deleted rules of projectID, oldest first.
// Pass enabled to keep only rules with that enabled value; nil returns all.
func (repo *RuleRepository) ListByProject(ctx context.Context, projectID string, enabled *bool) ([]*Rule, error) {
	query := "SELECT " + ruleColumns + " FROM rules WHERE project_id = ? AND deleted_at IS NULL"
	args := []any{projectID}
	if enabled != nil {
		query += " AND enabled = ?"
		args = append(args, *enabled)
	}
	query += " ORDER BY created_at, id"
	rows, err := repo.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	defer rows.Close()
	var out []*Rule
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Update changes the editable fields of r and sets updated_at/updated_by.
func (repo *RuleRepository) Update(ctx context.Context, actorID string, r *Rule) error {
	j, err := encodeJSON(r)
	if err != nil {
		return err
	}
	if r.ResponseMode == "" {
		r.ResponseMode = "single"
	}
	now := time.Now().UTC()
	res, err := repo.db.ExecContext(ctx,
		"UPDATE rules SET method = ?, path = ?, response_status = ?, response_headers = ?, response_body = ?, "+
			"enabled = ?, priority = ?, query_conditions = ?, header_conditions = ?, body_conditions = ?, delay_ms = ?, "+
			"fault = ?, response_mode = ?, responses = ?, state_set = ?, dataset = ?, dataset_config = ?, "+
			"updated_at = ?, updated_by = ? WHERE id = ? AND deleted_at IS NULL",
		r.Method, r.Path, r.ResponseStatus, j[0], r.ResponseBody, r.Enabled,
		r.Priority, j[1], j[2], j[3], r.DelayMs, r.Fault, r.ResponseMode, j[4], j[5], j[6], j[7], now, actorID, r.ID)
	if err != nil {
		return fmt.Errorf("update rule: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	r.UpdatedAt, r.UpdatedBy = now, actorID
	return nil
}

// SoftDelete fills deleted_at/deleted_by (and updated_*); the row stays.
func (repo *RuleRepository) SoftDelete(ctx context.Context, actorID, id string) error {
	now := time.Now().UTC()
	res, err := repo.db.ExecContext(ctx,
		"UPDATE rules SET deleted_at = ?, deleted_by = ?, updated_at = ?, updated_by = ? "+
			"WHERE id = ? AND deleted_at IS NULL",
		now, actorID, now, actorID, id)
	if err != nil {
		return fmt.Errorf("soft delete rule: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
