-- +goose Up
ALTER TABLE targets ADD COLUMN token_encrypted TEXT NOT NULL DEFAULT '';

-- +goose Down
-- SQLite keeps backward-compatible column on down migration.
SELECT 1;
