-- +goose Up
-- How urgent an issue is. Existing issues get none (not prioritized yet).
CREATE TYPE issue_priority AS ENUM ('none', 'low', 'medium', 'high', 'urgent');

ALTER TABLE issues ADD COLUMN priority issue_priority NOT NULL DEFAULT 'none';

-- +goose Down
ALTER TABLE issues DROP COLUMN priority;
DROP TYPE issue_priority;
