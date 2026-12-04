// Package requestlog holds the repository for mock request logs.
// Only the repository runs SQL on the request_logs table. The table has no audit columns.
//
// SQL note: placeholders are written as "?" (SQLite). Postgres uses $1, $2, ...;
// when moving to Postgres, rebind through one helper instead of editing each query.
package requestlog

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

// RequestLog is a row of the request_logs table. Headers is stored as JSON text.
type RequestLog struct {
	ID        string
	ProjectID string
	Method    string
	Path      string
	Status    int
	Query     string
	Headers   map[string]string
	Body      string
	// ResponseHeaders and ResponseBody are what the mock sent back.
	ResponseHeaders map[string]string
	ResponseBody    string
	DurationMs      int64
	RuleMatched     bool
	LoggedAt        time.Time
}

// RequestLogRepository is the only place that runs SQL on request_logs.
type RequestLogRepository struct {
	db *sql.DB
}

// NewRequestLogRepository returns a RequestLogRepository on db.
func NewRequestLogRepository(db *sql.DB) *RequestLogRepository {
	return &RequestLogRepository{db: db}
}

const logColumns = "id, project_id, method, path, query, status, headers, body, response_headers, response_body, " +
	"duration_ms, rule_matched, logged_at"

// Create inserts l with a new UUID. LoggedAt defaults to now (UTC) when zero.
func (repo *RequestLogRepository) Create(ctx context.Context, l *RequestLog) error {
	h := l.Headers
	if h == nil {
		h = map[string]string{}
	}
	hb, err := json.Marshal(h)
	if err != nil {
		return fmt.Errorf("encode headers: %w", err)
	}
	rh := l.ResponseHeaders
	if rh == nil {
		rh = map[string]string{}
	}
	rhb, err := json.Marshal(rh)
	if err != nil {
		return fmt.Errorf("encode response headers: %w", err)
	}
	id := store.NewID()
	at := l.LoggedAt
	if at.IsZero() {
		at = time.Now()
	}
	at = at.UTC()
	_, err = repo.db.ExecContext(ctx,
		"INSERT INTO request_logs ("+logColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, l.ProjectID, l.Method, l.Path, l.Query, l.Status, string(hb), l.Body, string(rhb), l.ResponseBody,
		l.DurationMs, l.RuleMatched, at)
	if err != nil {
		return fmt.Errorf("insert request log: %w", err)
	}
	l.ID, l.LoggedAt = id, at
	return nil
}

// ListByProject returns the logs of projectID, newest first.
func (repo *RequestLogRepository) ListByProject(ctx context.Context, projectID string, limit, offset int) ([]*RequestLog, error) {
	rows, err := repo.db.QueryContext(ctx,
		"SELECT "+logColumns+" FROM request_logs WHERE project_id = ? ORDER BY logged_at DESC, id LIMIT ? OFFSET ?",
		projectID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list request logs: %w", err)
	}
	defer rows.Close()
	var out []*RequestLog
	for rows.Next() {
		var l RequestLog
		var headers, respHeaders string
		if err := rows.Scan(&l.ID, &l.ProjectID, &l.Method, &l.Path, &l.Query, &l.Status, &headers, &l.Body,
			&respHeaders, &l.ResponseBody, &l.DurationMs, &l.RuleMatched, &l.LoggedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(headers), &l.Headers); err != nil {
			return nil, fmt.Errorf("decode headers: %w", err)
		}
		if err := json.Unmarshal([]byte(respHeaders), &l.ResponseHeaders); err != nil {
			return nil, fmt.Errorf("decode response headers: %w", err)
		}
		out = append(out, &l)
	}
	return out, rows.Err()
}

// DeleteOlderThan hard-deletes logs with logged_at before cutoff and returns the rows removed.
func (repo *RequestLogRepository) DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := repo.db.ExecContext(ctx, "DELETE FROM request_logs WHERE logged_at < ?", cutoff.UTC())
	if err != nil {
		return 0, fmt.Errorf("delete old request logs: %w", err)
	}
	return res.RowsAffected()
}
