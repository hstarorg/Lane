-- +goose Up
CREATE TABLE registries (
    id                 INTEGER PRIMARY KEY,
    server             TEXT NOT NULL,
    username           TEXT NOT NULL DEFAULT '',
    password_encrypted TEXT NOT NULL DEFAULT '',
    created_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE UNIQUE INDEX uk_registries_server ON registries (server);

-- +goose Down
DROP TABLE IF EXISTS registries;
