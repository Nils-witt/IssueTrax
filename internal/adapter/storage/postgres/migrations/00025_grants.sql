-- +goose Up
-- What service accounts may do. An account without a row is granted
-- nothing, so existing accounts (and their keys) lose access until a person
-- grants them scopes. Project keys are immutable, so grants name projects by
-- key.
CREATE TABLE service_account_grants (
    user_id      uuid PRIMARY KEY REFERENCES users (id),
    all_scopes   boolean NOT NULL,
    scopes       text[] NOT NULL,
    all_projects boolean NOT NULL,
    projects     text[] NOT NULL
);

-- Each key may narrow its account's grant further. Existing keys inherit
-- everything their account is granted.
ALTER TABLE api_keys
    ADD COLUMN all_scopes   boolean NOT NULL DEFAULT true,
    ADD COLUMN scopes       text[] NOT NULL DEFAULT '{}',
    ADD COLUMN all_projects boolean NOT NULL DEFAULT true,
    ADD COLUMN projects     text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE api_keys
    DROP COLUMN all_scopes,
    DROP COLUMN scopes,
    DROP COLUMN all_projects,
    DROP COLUMN projects;

DROP TABLE service_account_grants;
