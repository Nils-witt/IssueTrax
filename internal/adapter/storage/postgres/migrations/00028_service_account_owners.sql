-- +goose Up
-- Who created each service account. Only the owner and admins may change an
-- account's grant and keys. Accounts created before this migration have no
-- owner, so only admins may manage them.
CREATE TABLE service_account_owners (
    account_id uuid PRIMARY KEY REFERENCES users (id),
    owner_id   uuid NOT NULL REFERENCES users (id)
);

-- +goose Down
DROP TABLE service_account_owners;
