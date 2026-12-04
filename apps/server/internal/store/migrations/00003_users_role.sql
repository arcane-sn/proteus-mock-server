-- +goose Up
-- Adds the user role and normalizes existing emails to lowercase.
-- Uniqueness of email stays a repository check (soft-deleted rows keep their email).

ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user'));

UPDATE users SET email = lower(email);

-- +goose Down
ALTER TABLE users DROP COLUMN role;
