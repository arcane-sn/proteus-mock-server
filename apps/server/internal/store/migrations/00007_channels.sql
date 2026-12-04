-- +goose Up
-- Realtime notification channels (SSE / WebSocket). path is unique per project
-- among non-deleted rows.
CREATE TABLE channels (
    id          TEXT NOT NULL PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects (id),
    name        TEXT NOT NULL,
    path        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    enabled     BOOLEAN NOT NULL,
    created_at  TIMESTAMP NOT NULL,
    created_by  TEXT NOT NULL,
    updated_at  TIMESTAMP NOT NULL,
    updated_by  TEXT NOT NULL,
    deleted_at  TIMESTAMP NULL,
    deleted_by  TEXT NULL
);

CREATE INDEX idx_channels_project_id ON channels (project_id);
CREATE UNIQUE INDEX idx_channels_project_path ON channels (project_id, path) WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE channels;
