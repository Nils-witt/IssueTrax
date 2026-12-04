-- +goose Up
-- Whether a user wants issue notifications by email; on unless they turn
-- it off.
ALTER TABLE users ADD COLUMN email_notifications boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE users DROP COLUMN email_notifications;
