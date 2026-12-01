package memory

import (
	"context"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that OwnerRepository satisfies the driven port.
var _ port.ServiceAccountOwnerRepository = (*OwnerRepository)(nil)

// OwnerRepository implements port.ServiceAccountOwnerRepository on a Store.
type OwnerRepository struct{ s *Store }

// NewOwnerRepository returns an OwnerRepository backed by s.
func NewOwnerRepository(s *Store) *OwnerRepository { return &OwnerRepository{s: s} }

// GetMany returns the owners of accounts, omitting accounts without one.
func (r *OwnerRepository) GetMany(_ context.Context, accounts []domain.UserID) (map[domain.UserID]domain.UserID, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	owners := make(map[domain.UserID]domain.UserID, len(accounts))

	for _, id := range accounts {
		if owner, ok := r.s.data.owners[id]; ok {
			owners[id] = owner
		}
	}

	return owners, nil
}

// Put records owner as the owner of account.
func (r *OwnerRepository) Put(_ context.Context, account, owner domain.UserID) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	if _, ok := r.s.data.users[account]; !ok {
		return domain.ErrUserNotFound
	}

	if _, ok := r.s.data.users[owner]; !ok {
		return domain.ErrUserNotFound
	}

	r.s.data.owners[account] = owner

	return nil
}
