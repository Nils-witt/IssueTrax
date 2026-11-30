-- +goose Up
-- Per-project permissions for people. Every signed-in person has a
-- project's default role there; members may have a higher one. Existing
-- projects stay open to everyone as editors, as before.
ALTER TABLE projects
    ADD COLUMN default_role text NOT NULL DEFAULT 'editor'
        CONSTRAINT projects_default_role_check CHECK (default_role IN ('none', 'viewer', 'editor'));

CREATE TABLE project_members (
    project_id uuid NOT NULL REFERENCES projects (id),
    user_id    uuid NOT NULL REFERENCES users (id),
    role       text NOT NULL CONSTRAINT project_members_role_check CHECK (role IN ('viewer', 'editor', 'maintainer')),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (project_id, user_id)
);

-- Serves the per-request lookup of a person's roles.
CREATE INDEX project_members_user_idx ON project_members (user_id);

-- +goose Down
DROP TABLE project_members;

ALTER TABLE projects DROP COLUMN default_role;
