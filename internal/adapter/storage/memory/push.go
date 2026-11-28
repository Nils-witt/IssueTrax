package memory

import (
	"cmp"
	"context"
	"slices"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that PushSubscriptionRepository satisfies the driven port.
var _ port.PushSubscriptionRepository = (*PushSubscriptionRepository)(nil)

// PushSubscriptionRepository implements port.PushSubscriptionRepository on a Store.
type PushSubscriptionRepository struct{ s *Store }

// NewPushSubscriptionRepository returns a PushSubscriptionRepository backed by s.
func NewPushSubscriptionRepository(s *Store) *PushSubscriptionRepository {
	return &PushSubscriptionRepository{s: s}
}

// Save inserts sub or takes over the subscription with its endpoint.
func (r *PushSubscriptionRepository) Save(_ context.Context, sub domain.PushSubscription) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	if old, ok := r.s.data.pushSubscriptions[sub.Endpoint]; ok {
		sub.ID = old.ID
	}

	r.s.data.pushSubscriptions[sub.Endpoint] = clonePushSubscription(sub)

	return nil
}

// ListByUsers returns the subscriptions of users, oldest first.
func (r *PushSubscriptionRepository) ListByUsers(_ context.Context, users []domain.UserID) ([]domain.PushSubscription, error) {
	r.s.mu.RLock()

	subs := []domain.PushSubscription{}

	for _, sub := range r.s.data.pushSubscriptions {
		if slices.Contains(users, sub.UserID) {
			subs = append(subs, clonePushSubscription(sub))
		}
	}

	r.s.mu.RUnlock()

	slices.SortFunc(subs, func(a, b domain.PushSubscription) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID.String(), b.ID.String()))
	})

	return subs, nil
}

// Delete removes the subscription with id, if any.
func (r *PushSubscriptionRepository) Delete(_ context.Context, id domain.PushSubscriptionID) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	for endpoint, sub := range r.s.data.pushSubscriptions {
		if sub.ID == id {
			delete(r.s.data.pushSubscriptions, endpoint)
		}
	}

	return nil
}

// DeleteByEndpoint removes user's subscription with endpoint, if any.
func (r *PushSubscriptionRepository) DeleteByEndpoint(_ context.Context, user domain.UserID, endpoint string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	if sub, ok := r.s.data.pushSubscriptions[endpoint]; ok && sub.UserID == user {
		delete(r.s.data.pushSubscriptions, endpoint)
	}

	return nil
}

// clonePushSubscription copies sub's keys so stored subscriptions never
// alias caller memory.
func clonePushSubscription(sub domain.PushSubscription) domain.PushSubscription {
	sub.P256dh = slices.Clone(sub.P256dh)
	sub.Auth = slices.Clone(sub.Auth)

	return sub
}
