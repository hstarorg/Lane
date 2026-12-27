-- +goose Up
ALTER TABLE projects ALTER COLUMN target_id DROP NOT NULL;

-- +goose Down
ALTER TABLE projects ALTER COLUMN target_id SET NOT NULL;
