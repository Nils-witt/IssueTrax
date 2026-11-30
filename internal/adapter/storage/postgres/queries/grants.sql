-- name: GetServiceAccountGrants :many
SELECT * FROM service_account_grants WHERE user_id = ANY(@user_ids::uuid[]);

-- name: PutServiceAccountGrant :exec
INSERT INTO service_account_grants (user_id, all_scopes, scopes, all_projects, projects, all_storages, storages)
VALUES (@user_id, @all_scopes, @scopes, @all_projects, @projects, @all_storages, @storages)
ON CONFLICT (user_id) DO UPDATE
SET all_scopes = excluded.all_scopes, scopes = excluded.scopes,
    all_projects = excluded.all_projects, projects = excluded.projects,
    all_storages = excluded.all_storages, storages = excluded.storages;
