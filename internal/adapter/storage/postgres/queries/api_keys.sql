-- name: CreateAPIKey :exec
INSERT INTO api_keys (
    id, user_id, name, token_hash, prefix, created_by, created_at, expires_at, last_used_at, revoked_at,
    all_scopes, scopes, all_projects, projects, all_storages, storages
)
VALUES (
    @id, @user_id, @name, @token_hash, @prefix, @created_by, @created_at, @expires_at, @last_used_at, @revoked_at,
    @all_scopes, @scopes, @all_projects, @projects, @all_storages, @storages
);

-- name: GetAPIKey :one
SELECT * FROM api_keys WHERE id = @id;

-- name: GetAPIKeyByHash :one
SELECT * FROM api_keys WHERE token_hash = @token_hash;

-- name: ListAPIKeysByUser :many
SELECT * FROM api_keys WHERE user_id = @user_id ORDER BY created_at DESC, id DESC;

-- Records a use of an active key. It never touches revoked_at, so a key
-- revoked while a request using it is in flight stays revoked.
-- name: TouchAPIKeyLastUsed :exec
UPDATE api_keys SET last_used_at = @last_used_at WHERE id = @id AND revoked_at IS NULL;

-- Revocation is final: a key keeps the time it was first revoked.
-- name: RevokeAPIKey :one
UPDATE api_keys SET revoked_at = COALESCE(revoked_at, @revoked_at::timestamptz) WHERE id = @id
RETURNING revoked_at;
