-- +goose NO TRANSACTION
-- +goose Up
-- A failed concurrent build leaves an invalid index that IF NOT EXISTS would skip.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_index
        WHERE indexrelid = to_regclass('uk_users_singleton')
          AND indrelid = 'users'::regclass AND NOT indisvalid
    ) THEN
        DROP INDEX uk_users_singleton;
    END IF;
END $$;
-- +goose StatementEnd
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS uk_users_singleton ON users ((1));

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS uk_users_singleton;
