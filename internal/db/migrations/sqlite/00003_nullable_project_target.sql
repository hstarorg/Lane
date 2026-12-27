-- +goose NO TRANSACTION
-- +goose Up
PRAGMA foreign_keys = OFF;
BEGIN;
CREATE TABLE projects_new (
    id                 INTEGER PRIMARY KEY,
    name               TEXT    NOT NULL,
    display_name       TEXT    NOT NULL DEFAULT '',
    description        TEXT    NOT NULL DEFAULT '',
    target_type        TEXT    NOT NULL,
    target_id          INTEGER REFERENCES targets(id),
    state              TEXT    NOT NULL DEFAULT 'inactive',
    manifest_yaml      TEXT    NOT NULL DEFAULT '',
    k8s_namespace      TEXT    NOT NULL DEFAULT 'default',
    env_vars           TEXT    NOT NULL DEFAULT '{}',
    secrets_encrypted  TEXT    NOT NULL DEFAULT '',
    current_release_id INTEGER,
    created_at         TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at         TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    deleted_at         TEXT
);
INSERT INTO projects_new (
    id, name, display_name, description, target_type, target_id,
    state, manifest_yaml, k8s_namespace, env_vars, secrets_encrypted,
    current_release_id, created_at, updated_at, deleted_at
)
SELECT
    id, name, display_name, description, target_type, target_id,
    state, manifest_yaml, k8s_namespace, env_vars, secrets_encrypted,
    current_release_id, created_at, updated_at, deleted_at
FROM projects;
DROP TABLE projects;
ALTER TABLE projects_new RENAME TO projects;
CREATE UNIQUE INDEX uk_projects_name ON projects (name) WHERE deleted_at IS NULL;
CREATE INDEX idx_projects_target_id ON projects (target_id) WHERE deleted_at IS NULL;
COMMIT;
PRAGMA foreign_keys = ON;

-- +goose Down
PRAGMA foreign_keys = OFF;
BEGIN;
CREATE TABLE projects_old (
    id                 INTEGER PRIMARY KEY,
    name               TEXT    NOT NULL,
    display_name       TEXT    NOT NULL DEFAULT '',
    description        TEXT    NOT NULL DEFAULT '',
    target_type        TEXT    NOT NULL,
    target_id          INTEGER NOT NULL REFERENCES targets(id),
    state              TEXT    NOT NULL DEFAULT 'inactive',
    manifest_yaml      TEXT    NOT NULL DEFAULT '',
    k8s_namespace      TEXT    NOT NULL DEFAULT 'default',
    env_vars           TEXT    NOT NULL DEFAULT '{}',
    secrets_encrypted  TEXT    NOT NULL DEFAULT '',
    current_release_id INTEGER,
    created_at         TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at         TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    deleted_at         TEXT
);
INSERT INTO projects_old (
    id, name, display_name, description, target_type, target_id,
    state, manifest_yaml, k8s_namespace, env_vars, secrets_encrypted,
    current_release_id, created_at, updated_at, deleted_at
)
SELECT
    id, name, display_name, description, target_type, target_id,
    state, manifest_yaml, k8s_namespace, env_vars, secrets_encrypted,
    current_release_id, created_at, updated_at, deleted_at
FROM projects;
DROP TABLE projects;
ALTER TABLE projects_old RENAME TO projects;
CREATE UNIQUE INDEX uk_projects_name ON projects (name) WHERE deleted_at IS NULL;
CREATE INDEX idx_projects_target_id ON projects (target_id) WHERE deleted_at IS NULL;
COMMIT;
PRAGMA foreign_keys = ON;
