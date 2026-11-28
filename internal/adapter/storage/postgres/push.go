package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/adapter/storage/postgres/sqlc"
	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that PushSubscriptionRepository satisfies the driven port.
var _ port.PushSubscriptionRepository = (*PushSubscriptionRepository)(nil)

// PushSubscriptionRepository implements port.PushSubscriptionRepository.
type PushSubscriptionRepository struct{ db *DB }

// NewPushSubscriptionRepository returns a PushSubscriptionRepository on db.
func NewPushSubscriptionRepository(db *DB) *PushSubscriptionRepository {
	return &PushSubscriptionRepository{db: db}
}

// Save inserts sub or takes over the row with its endpoint.
func (r *PushSubscriptionRepository) Save(ctx context.Context, sub domain.PushSubscription) error {
	err := r.db.queries(ctx).SavePushSubscription(ctx, sqlc.SavePushSubscriptionParams{
		ID:        uuid.UUID(sub.ID),
		UserID:    uuid.UUID(sub.UserID),
		Endpoint:  sub.Endpoint,
		P256dh:    sub.P256dh,
		Auth:      sub.Auth,
		CreatedAt: sub.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("upsert push subscription: %w", err)
	}

	return nil
}

// ListByUsers returns the subscriptions of users, oldest first.
func (r *PushSubscriptionRepository) ListByUsers(ctx context.Context, users []domain.UserID) ([]domain.PushSubscription, error) {
	ids := make([]uuid.UUID, 0, len(users))
	for _, u := range users {
		ids = append(ids, uuid.UUID(u))
	}

	rows, err := r.db.queries(ctx).ListPushSubscriptionsByUsers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("select push subscriptions: %w", err)
	}

	subs := make([]domain.PushSubscription, 0, len(rows))
	for _, row := range rows {
		subs = append(subs, domain.PushSubscription{
			ID:        domain.PushSubscriptionID(row.ID),
			UserID:    domain.UserID(row.UserID),
			Endpoint:  row.Endpoint,
			P256dh:    row.P256dh,
			Auth:      row.Auth,
			CreatedAt: row.CreatedAt.UTC(),
		})
	}

	return subs, nil
}

// Delete removes the subscription with id, if any.
func (r *PushSubscriptionRepository) Delete(ctx context.Context, id domain.PushSubscriptionID) error {
	if err := r.db.queries(ctx).DeletePushSubscription(ctx, uuid.UUID(id)); err != nil {
		return fmt.Errorf("delete push subscription: %w", err)
	}

	return nil
}

// DeleteByEndpoint removes user's subscription with endpoint, if any.
func (r *PushSubscriptionRepository) DeleteByEndpoint(ctx context.Context, user domain.UserID, endpoint string) error {
	err := r.db.queries(ctx).DeletePushSubscriptionByEndpoint(ctx, sqlc.DeletePushSubscriptionByEndpointParams{
		UserID: uuid.UUID(user), Endpoint: endpoint,
	})
	if err != nil {
		return fmt.Errorf("delete push subscription: %w", err)
	}

	return nil
}
