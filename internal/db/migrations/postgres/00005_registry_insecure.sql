-- +goose Up
ALTER TABLE registries ADD COLUMN is_insecure BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE registries DROP COLUMN IF EXISTS is_insecure;
