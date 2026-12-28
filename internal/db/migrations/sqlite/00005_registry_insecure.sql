-- +goose Up
ALTER TABLE registries ADD COLUMN is_insecure INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE registries DROP COLUMN is_insecure;
