-- name: GetServiceAccountOwners :many
SELECT account_id, owner_id FROM service_account_owners WHERE account_id = ANY(@account_ids::uuid[]);

-- name: PutServiceAccountOwner :exec
INSERT INTO service_account_owners (account_id, owner_id)
VALUES (@account_id, @owner_id)
ON CONFLICT (account_id) DO UPDATE SET owner_id = excluded.owner_id;
