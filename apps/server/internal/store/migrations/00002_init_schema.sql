-- +goose Up
-- IDs are UUID strings generated in Go. Audit *_by columns hold users.id.
-- users.email has no UNIQUE constraint: uniqueness among non-deleted users is
-- checked in the repository inside the insert transaction.

CREATE TABLE users (
    id            TEXT NOT NULL PRIMARY KEY,
    email         TEXT NOT NULL,
    name          TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMP NOT NULL,
    created_by    TEXT NOT NULL,
    updated_at    TIMESTAMP NOT NULL,
    updated_by    TEXT NOT NULL,
    deleted_at    TIMESTAMP NULL,
    deleted_by    TEXT NULL
);

CREATE INDEX idx_users_email ON users (email);

CREATE TABLE refresh_tokens (
    id         TEXT NOT NULL PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    revoked_at TIMESTAMP NULL,
    created_at TIMESTAMP NOT NULL,
    created_by TEXT NOT NULL,
    updated_at TIMESTAMP NOT NULL,
    updated_by TEXT NOT NULL,
    deleted_at TIMESTAMP NULL,
    deleted_by TEXT NULL
);

CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens (user_id);
CREATE INDEX idx_refresh_tokens_token_hash ON refresh_tokens (token_hash);

CREATE TABLE projects (
    id         TEXT NOT NULL PRIMARY KEY,
    owner_id   TEXT NOT NULL REFERENCES users (id),
    name       TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL,
    created_by TEXT NOT NULL,
    updated_at TIMESTAMP NOT NULL,
    updated_by TEXT NOT NULL,
    deleted_at TIMESTAMP NULL,
    deleted_by TEXT NULL
);

CREATE INDEX idx_projects_owner_id ON projects (owner_id);

CREATE TABLE project_members (
    id         TEXT NOT NULL PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects (id),
    user_id    TEXT NOT NULL REFERENCES users (id),
    created_at TIMESTAMP NOT NULL,
    created_by TEXT NOT NULL,
    updated_at TIMESTAMP NOT NULL,
    updated_by TEXT NOT NULL,
    deleted_at TIMESTAMP NULL,
    deleted_by TEXT NULL
);

CREATE INDEX idx_project_members_project_id ON project_members (project_id);
CREATE INDEX idx_project_members_user_id ON project_members (user_id);

CREATE TABLE rules (
    id               TEXT NOT NULL PRIMARY KEY,
    project_id       TEXT NOT NULL REFERENCES projects (id),
    method           TEXT NOT NULL,
    path             TEXT NOT NULL,
    response_status  INTEGER NOT NULL,
    response_headers TEXT NOT NULL,
    response_body    TEXT NOT NULL,
    enabled          BOOLEAN NOT NULL,
    created_at       TIMESTAMP NOT NULL,
    created_by       TEXT NOT NULL,
    updated_at       TIMESTAMP NOT NULL,
    updated_by       TEXT NOT NULL,
    deleted_at       TIMESTAMP NULL,
    deleted_by       TEXT NULL
);

CREATE INDEX idx_rules_project_id ON rules (project_id);

-- request_logs has no audit columns; logged_at only drives the 24h retention.
-- Soft-deleted projects stay in the table, so the FK never breaks.
CREATE TABLE request_logs (
    id           TEXT NOT NULL PRIMARY KEY,
    project_id   TEXT NOT NULL REFERENCES projects (id),
    method       TEXT NOT NULL,
    path         TEXT NOT NULL,
    status       INTEGER NOT NULL,
    headers      TEXT NOT NULL,
    body         TEXT NOT NULL,
    duration_ms  INTEGER NOT NULL,
    rule_matched BOOLEAN NOT NULL,
    logged_at    TIMESTAMP NOT NULL
);

CREATE INDEX idx_request_logs_logged_at ON request_logs (logged_at);
CREATE INDEX idx_request_logs_project_id ON request_logs (project_id);

-- +goose Down
DROP TABLE request_logs;
DROP TABLE rules;
DROP TABLE project_members;
DROP TABLE projects;
DROP TABLE refresh_tokens;
DROP TABLE users;
