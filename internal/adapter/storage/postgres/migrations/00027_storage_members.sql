-- +goose Up
-- Per-storage permissions for people, inherited down the storage tree:
-- every signed-in person has a storage's default role in it and its
-- subtree; members may have a higher one. Existing root storages stay open
-- to everyone as editors, as before; child storages only inherit.
ALTER TABLE storages
    ADD COLUMN default_role text NOT NULL DEFAULT 'none'
        CONSTRAINT storages_default_role_check CHECK (default_role IN ('none', 'viewer', 'editor'));

UPDATE storages SET default_role = 'editor' WHERE parent_id IS NULL;

CREATE TABLE storage_members (
    storage_id uuid NOT NULL REFERENCES storages (id),
    user_id    uuid NOT NULL REFERENCES users (id),
    role       text NOT NULL CONSTRAINT storage_members_role_check CHECK (role IN ('viewer', 'editor', 'maintainer')),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (storage_id, user_id)
);

-- Serves the per-request lookup of a person's roles.
CREATE INDEX storage_members_user_idx ON storage_members (user_id);

-- Grants may limit the storage scopes to some storages and their subtrees.
-- Existing grants and keys keep reaching every storage, as before.
ALTER TABLE service_account_grants
    ADD COLUMN all_storages boolean NOT NULL DEFAULT true,
    ADD COLUMN storages     uuid[] NOT NULL DEFAULT '{}';

ALTER TABLE api_keys
    ADD COLUMN all_storages boolean NOT NULL DEFAULT true,
    ADD COLUMN storages     uuid[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE api_keys
    DROP COLUMN all_storages,
    DROP COLUMN storages;

ALTER TABLE service_account_grants
    DROP COLUMN all_storages,
    DROP COLUMN storages;

DROP TABLE storage_members;

ALTER TABLE storages DROP COLUMN default_role;
