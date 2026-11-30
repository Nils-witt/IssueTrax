package memory

import (
	"context"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that GrantRepository satisfies the driven port.
var _ port.ServiceAccountGrantRepository = (*GrantRepository)(nil)

// GrantRepository implements port.ServiceAccountGrantRepository on a Store.
type GrantRepository struct{ s *Store }

// NewGrantRepository returns a GrantRepository backed by s.
func NewGrantRepository(s *Store) *GrantRepository { return &GrantRepository{s: s} }

// GetMany returns the grants of accounts; missing ones are the zero Grant.
func (r *GrantRepository) GetMany(_ context.Context, accounts []domain.UserID) (map[domain.UserID]domain.Grant, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	grants := make(map[domain.UserID]domain.Grant, len(accounts))
	for _, id := range accounts {
		grants[id] = cloneGrant(r.s.data.grants[id])
	}

	return grants, nil
}

// Put creates or replaces the grant of account.
func (r *GrantRepository) Put(_ context.Context, account domain.UserID, grant domain.Grant) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	r.s.data.grants[account] = cloneGrant(grant)

	return nil
}
