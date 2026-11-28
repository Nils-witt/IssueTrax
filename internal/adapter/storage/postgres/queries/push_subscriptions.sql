-- name: SavePushSubscription :exec
INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, created_at)
VALUES (@id, @user_id, @endpoint, @p256dh, @auth, @created_at)
ON CONFLICT (endpoint) DO UPDATE
SET user_id = EXCLUDED.user_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth, created_at = EXCLUDED.created_at;

-- name: ListPushSubscriptionsByUsers :many
SELECT * FROM push_subscriptions
WHERE user_id = ANY(@user_ids::uuid[])
ORDER BY created_at, id;

-- name: DeletePushSubscription :exec
DELETE FROM push_subscriptions WHERE id = @id;

-- name: DeletePushSubscriptionByEndpoint :exec
DELETE FROM push_subscriptions WHERE user_id = @user_id AND endpoint = @endpoint;
