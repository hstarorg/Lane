-- +goose Up
CREATE TABLE registries (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    server             TEXT        NOT NULL,
    username           TEXT        NOT NULL DEFAULT '',
    password_encrypted TEXT        NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uk_registries_server ON registries (server);

-- +goose Down
DROP TABLE IF EXISTS registries;
