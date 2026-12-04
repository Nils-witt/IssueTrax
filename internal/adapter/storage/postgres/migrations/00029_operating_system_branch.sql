-- +goose Up
-- The release branch or channel of an operating system (e.g. "stable", "LTS").
ALTER TABLE module_operating_systems ADD COLUMN branch text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE module_operating_systems DROP COLUMN branch;
