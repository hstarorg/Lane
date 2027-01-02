-- +goose Up
CREATE UNIQUE INDEX IF NOT EXISTS uk_users_singleton ON users ((1));

-- +goose Down
DROP INDEX IF EXISTS uk_users_singleton;
