-- +goose Up
-- Refresh token rotation: tokens of one login share a family_id; used_at marks a
-- rotated (already used) token so its reuse can revoke the whole family.

ALTER TABLE refresh_tokens ADD COLUMN family_id TEXT NOT NULL DEFAULT '';
ALTER TABLE refresh_tokens ADD COLUMN used_at TIMESTAMP NULL;

CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens (family_id);

-- +goose Down
DROP INDEX idx_refresh_tokens_family_id;
ALTER TABLE refresh_tokens DROP COLUMN used_at;
ALTER TABLE refresh_tokens DROP COLUMN family_id;
