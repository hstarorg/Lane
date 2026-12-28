-- +goose Up
ALTER TABLE targets ADD COLUMN token_encrypted TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE targets DROP COLUMN token_encrypted;
