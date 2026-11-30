-- name: CreateStorage :exec
INSERT INTO storages (id, parent_id, name, default_role, created_at, updated_at)
VALUES (@id, @parent_id, @name, @default_role, @created_at, @updated_at);

-- name: UpdateStorage :execrows
UPDATE storages
SET parent_id = @parent_id, name = @name, default_role = @default_role, updated_at = @updated_at
WHERE id = @id;

-- name: GetStorage :one
SELECT s.id, s.parent_id, s.name, s.default_role, s.created_at, s.updated_at,
       (SELECT count(*) FROM storages c WHERE c.parent_id = s.id)::bigint AS child_count,
       (SELECT count(*) FROM storage_items i WHERE i.storage_id = s.id AND i.deleted_at IS NULL)::bigint AS item_count
FROM storages s
WHERE s.id = @id;

-- name: ListStorageChildren :many
-- One page of the children of @parent_id within reach (every storage with
-- @all_storages, else the subtrees of @storage_ids). A NULL parent lists the
-- topmost storages within reach: those whose parent is not within reach.
WITH RECURSIVE reach (id) AS (
    SELECT s.id FROM storages s WHERE NOT @all_storages::boolean AND s.id = ANY (@storage_ids::uuid[])
    UNION
    SELECT s.id FROM storages s JOIN reach r ON s.parent_id = r.id
)
SELECT s.id, s.parent_id, s.name, s.default_role, s.created_at, s.updated_at,
       (SELECT count(*) FROM storages c WHERE c.parent_id = s.id)::bigint AS child_count,
       (SELECT count(*) FROM storage_items i WHERE i.storage_id = s.id AND i.deleted_at IS NULL)::bigint AS item_count
FROM storages s
WHERE (@all_storages::boolean OR s.id IN (SELECT id FROM reach))
  AND (s.parent_id IS NOT DISTINCT FROM sqlc.narg('parent_id')::uuid
       OR (sqlc.narg('parent_id')::uuid IS NULL AND NOT @all_storages::boolean
           AND s.parent_id NOT IN (SELECT id FROM reach)))
  AND (NOT @has_cursor::boolean OR (lower(s.name), s.id) > (@cursor_name::text, @cursor_id::uuid))
ORDER BY lower(s.name), s.id
LIMIT @row_limit;

-- name: CountStorageChildren :one
-- Counts what ListStorageChildren lists across all pages.
WITH RECURSIVE reach (id) AS (
    SELECT s.id FROM storages s WHERE NOT @all_storages::boolean AND s.id = ANY (@storage_ids::uuid[])
    UNION
    SELECT s.id FROM storages s JOIN reach r ON s.parent_id = r.id
)
SELECT count(*) FROM storages s
WHERE (@all_storages::boolean OR s.id IN (SELECT id FROM reach))
  AND (s.parent_id IS NOT DISTINCT FROM sqlc.narg('parent_id')::uuid
       OR (sqlc.narg('parent_id')::uuid IS NULL AND NOT @all_storages::boolean
           AND s.parent_id NOT IN (SELECT id FROM reach)));

-- name: GetStoragePaths :many
-- Each storage among @ids with all its ancestors, one row per (storage,
-- ancestor) with the ancestor's distance above it (0 for the storage
-- itself), farthest first. The depth limit stops on a (prevented) cycle.
WITH RECURSIVE up (storage_id, ancestor_id, depth) AS (
    SELECT s.id, s.id, 0 FROM storages s WHERE s.id = ANY (@ids::uuid[])
    UNION ALL
    SELECT u.storage_id, s.parent_id, u.depth + 1
    FROM up u JOIN storages s ON s.id = u.ancestor_id
    WHERE s.parent_id IS NOT NULL AND u.depth < 1000
)
SELECT storage_id::uuid AS storage_id, ancestor_id::uuid AS ancestor_id, depth::integer AS depth
FROM up
ORDER BY storage_id, depth DESC;

-- name: StorageIsDescendant :one
-- Walks candidate's ancestors; UNION (not UNION ALL) stops on a cycle.
WITH RECURSIVE ancestors (id) AS (
    SELECT s.parent_id FROM storages s WHERE s.id = @candidate::uuid AND s.parent_id IS NOT NULL
    UNION
    SELECT s.parent_id FROM storages s JOIN ancestors a ON s.id = a.id WHERE s.parent_id IS NOT NULL
)
SELECT EXISTS (SELECT 1 FROM ancestors WHERE ancestors.id = @ancestor::uuid);

-- name: LockStorageTree :exec
-- Serializes storage moves until the transaction ends. The key is an
-- arbitrary constant reserved for the storage tree.
SELECT pg_advisory_xact_lock(7320414101);
