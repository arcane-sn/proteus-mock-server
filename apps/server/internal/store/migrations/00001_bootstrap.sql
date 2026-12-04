-- +goose Up
-- Baseline migration so the embedded migrations directory is never empty.
-- Table migrations are added in following migration files.
SELECT 1;

-- +goose Down
SELECT 1;
