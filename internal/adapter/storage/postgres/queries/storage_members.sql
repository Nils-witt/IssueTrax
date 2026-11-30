-- name: GetStorageMember :one
SELECT storage_id, user_id, role, created_at
FROM storage_members
WHERE storage_id = @storage_id AND user_id = @user_id;

-- name: ListStorageMembers :many
SELECT storage_id, user_id, role, created_at
FROM storage_members
WHERE storage_id = @storage_id;

-- name: PutStorageMember :exec
INSERT INTO storage_members (storage_id, user_id, role, created_at)
VALUES (@storage_id, @user_id, @role, @created_at)
ON CONFLICT (storage_id, user_id) DO UPDATE SET role = excluded.role;

-- name: DeleteStorageMember :exec
DELETE FROM storage_members WHERE storage_id = @storage_id AND user_id = @user_id;

-- name: GetStorageRolesOfUser :many
-- Every storage that gives the user a role directly, with its default role
-- and the user's membership role ('none' without membership).
SELECT s.id, s.default_role, coalesce(m.role, 'none')::text AS member_role
FROM storages s
LEFT JOIN storage_members m ON m.storage_id = s.id AND m.user_id = @user_id
WHERE s.default_role <> 'none' OR m.role IS NOT NULL;
