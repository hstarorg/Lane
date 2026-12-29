-- +goose NO TRANSACTION
-- +goose Up
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS uk_users_singleton ON users ((1));

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS uk_users_singleton;
