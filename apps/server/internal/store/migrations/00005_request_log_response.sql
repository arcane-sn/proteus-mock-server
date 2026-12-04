-- +goose Up
ALTER TABLE request_logs ADD COLUMN query TEXT NOT NULL DEFAULT '';
ALTER TABLE request_logs ADD COLUMN response_headers TEXT NOT NULL DEFAULT '{}';
ALTER TABLE request_logs ADD COLUMN response_body TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE request_logs DROP COLUMN response_body;
ALTER TABLE request_logs DROP COLUMN response_headers;
ALTER TABLE request_logs DROP COLUMN query;
