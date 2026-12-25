-- +goose Up
CREATE TABLE targets (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name         TEXT        NOT NULL,
    target_type  TEXT        NOT NULL,
    mode         TEXT        NOT NULL DEFAULT 'agent',
    token_hash   TEXT        NOT NULL DEFAULT '',
    agent_info   JSONB       NOT NULL DEFAULT '{}'::jsonb,
    last_seen_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at   TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_targets_name ON targets (name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX uk_targets_token_hash ON targets (token_hash) WHERE token_hash <> '' AND deleted_at IS NULL;

CREATE TABLE projects (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name               TEXT        NOT NULL,
    display_name       TEXT        NOT NULL DEFAULT '',
    description        TEXT        NOT NULL DEFAULT '',
    target_type        TEXT        NOT NULL,
    target_id          BIGINT      NOT NULL REFERENCES targets(id),
    state              TEXT        NOT NULL DEFAULT 'inactive',
    manifest_yaml      TEXT        NOT NULL DEFAULT '',
    k8s_namespace      TEXT        NOT NULL DEFAULT 'default',
    env_vars           JSONB       NOT NULL DEFAULT '{}'::jsonb,
    secrets_encrypted  TEXT        NOT NULL DEFAULT '',
    current_release_id BIGINT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at         TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_projects_name ON projects (name) WHERE deleted_at IS NULL;
CREATE INDEX idx_projects_target_id ON projects (target_id) WHERE deleted_at IS NULL;

CREATE TABLE releases (
    id                     BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id             BIGINT      NOT NULL REFERENCES projects(id),
    target_id              BIGINT      NOT NULL REFERENCES targets(id),
    seq                    BIGINT      NOT NULL,
    version                TEXT        NOT NULL DEFAULT '',
    note                   TEXT        NOT NULL DEFAULT '',
    status                 TEXT        NOT NULL DEFAULT 'pending',
    snapshot_manifest      TEXT        NOT NULL DEFAULT '',
    snapshot_k8s_namespace TEXT        NOT NULL DEFAULT 'default',
    snapshot_env_vars      JSONB       NOT NULL DEFAULT '{}'::jsonb,
    error_message          TEXT        NOT NULL DEFAULT '',
    started_at             TIMESTAMPTZ,
    finished_at            TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uk_releases_project_id_seq ON releases (project_id, seq DESC);
CREATE UNIQUE INDEX uk_releases_project_id_status ON releases (project_id) WHERE status IN ('pending', 'running');

CREATE TABLE release_steps (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    release_id    BIGINT      NOT NULL REFERENCES releases(id),
    step_order    BIGINT      NOT NULL,
    step_key      TEXT        NOT NULL,
    step_name     TEXT        NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'pending',
    error_message TEXT        NOT NULL DEFAULT '',
    log_text      TEXT        NOT NULL DEFAULT '',
    started_at    TIMESTAMPTZ,
    finished_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uk_release_steps_release_id_step_order ON release_steps (release_id, step_order);

-- +goose Down
DROP TABLE IF EXISTS release_steps;
DROP TABLE IF EXISTS releases;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS targets;
