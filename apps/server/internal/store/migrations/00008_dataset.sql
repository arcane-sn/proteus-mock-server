-- +goose Up
ALTER TABLE rules ADD COLUMN dataset TEXT NOT NULL DEFAULT '[]';
ALTER TABLE rules ADD COLUMN dataset_config TEXT NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE rules DROP COLUMN dataset_config;
ALTER TABLE rules DROP COLUMN dataset;
