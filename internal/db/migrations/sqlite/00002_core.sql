-- +goose Up
CREATE TABLE targets (
    id           INTEGER PRIMARY KEY,
    name         TEXT NOT NULL,
    target_type  TEXT NOT NULL,
    mode         TEXT NOT NULL DEFAULT 'agent',
    token_hash   TEXT NOT NULL DEFAULT '',
    agent_info   TEXT NOT NULL DEFAULT '{}',
    last_seen_at TEXT,
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    deleted_at   TEXT
);
CREATE UNIQUE INDEX uk_targets_name ON targets (name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX uk_targets_token_hash ON targets (token_hash) WHERE token_hash <> '' AND deleted_at IS NULL;

CREATE TABLE projects (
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
CREATE UNIQUE INDEX uk_projects_name ON projects (name) WHERE deleted_at IS NULL;
CREATE INDEX idx_projects_target_id ON projects (target_id) WHERE deleted_at IS NULL;

CREATE TABLE releases (
    id                     INTEGER PRIMARY KEY,
    project_id             INTEGER NOT NULL REFERENCES projects(id),
    target_id              INTEGER NOT NULL REFERENCES targets(id),
    seq                    INTEGER NOT NULL,
    version                TEXT    NOT NULL DEFAULT '',
    note                   TEXT    NOT NULL DEFAULT '',
    status                 TEXT    NOT NULL DEFAULT 'pending',
    snapshot_manifest      TEXT    NOT NULL DEFAULT '',
    snapshot_k8s_namespace TEXT    NOT NULL DEFAULT 'default',
    snapshot_env_vars      TEXT    NOT NULL DEFAULT '{}',
    error_message          TEXT    NOT NULL DEFAULT '',
    started_at             TEXT,
    finished_at            TEXT,
    created_at             TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE UNIQUE INDEX uk_releases_project_id_seq ON releases (project_id, seq DESC);
CREATE UNIQUE INDEX uk_releases_project_id_status ON releases (project_id) WHERE status IN ('pending', 'running');

CREATE TABLE release_steps (
    id            INTEGER PRIMARY KEY,
    release_id    INTEGER NOT NULL REFERENCES releases(id),
    step_order    INTEGER NOT NULL,
    step_key      TEXT    NOT NULL,
    step_name     TEXT    NOT NULL,
    status        TEXT    NOT NULL DEFAULT 'pending',
    error_message TEXT    NOT NULL DEFAULT '',
    log_text      TEXT    NOT NULL DEFAULT '',
    started_at    TEXT,
    finished_at   TEXT,
    created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE UNIQUE INDEX uk_release_steps_release_id_step_order ON release_steps (release_id, step_order);

-- +goose Down
DROP TABLE IF EXISTS release_steps;
DROP TABLE IF EXISTS releases;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS targets;
