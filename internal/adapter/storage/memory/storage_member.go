package memory

import (
	"context"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that StorageMemberRepository satisfies the driven port.
var _ port.StorageMemberRepository = (*StorageMemberRepository)(nil)

// storageMemberKey identifies a storage membership.
type storageMemberKey struct {
	storage domain.StorageID
	user    domain.UserID
}

// StorageMemberRepository implements port.StorageMemberRepository on a Store.
type StorageMemberRepository struct{ s *Store }

// NewStorageMemberRepository returns a StorageMemberRepository backed by s.
func NewStorageMemberRepository(s *Store) *StorageMemberRepository {
	return &StorageMemberRepository{s: s}
}

// Get returns user's membership in storage.
func (r *StorageMemberRepository) Get(_ context.Context, storage domain.StorageID, user domain.UserID) (domain.StorageMember, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	m, ok := r.s.data.storageMembers[storageMemberKey{storage, user}]
	if !ok {
		return domain.StorageMember{}, domain.ErrStorageMemberNotFound
	}

	return m, nil
}

// List returns the members of storage.
func (r *StorageMemberRepository) List(_ context.Context, storage domain.StorageID) ([]domain.StorageMember, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	members := []domain.StorageMember{}

	for k, m := range r.s.data.storageMembers {
		if k.storage == storage {
			members = append(members, m)
		}
	}

	return members, nil
}

// Put creates or replaces a membership, keeping the original CreatedAt.
//
//nolint:dupl // ProjectMemberRepository.Put is the same for projects
func (r *StorageMemberRepository) Put(_ context.Context, m domain.StorageMember) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	if _, ok := r.s.data.storages[m.Storage]; !ok {
		return domain.ErrStorageNotFound
	}

	if _, ok := r.s.data.users[m.User]; !ok {
		return domain.ErrUserNotFound
	}

	k := storageMemberKey{m.Storage, m.User}
	if old, ok := r.s.data.storageMembers[k]; ok {
		m.CreatedAt = old.CreatedAt
	}

	r.s.data.storageMembers[k] = m

	return nil
}

// Delete removes a membership; unknown ones are ignored.
func (r *StorageMemberRepository) Delete(_ context.Context, storage domain.StorageID, user domain.UserID) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	delete(r.s.data.storageMembers, storageMemberKey{storage, user})

	return nil
}

// DirectRoles returns user's role given directly on every storage where it
// is not none.
func (r *StorageMemberRepository) DirectRoles(
	_ context.Context, user domain.UserID,
) (map[domain.StorageID]domain.ProjectRole, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	roles := map[domain.StorageID]domain.ProjectRole{}

	for id, st := range r.s.data.storages {
		role := domain.EffectiveProjectRole(st.DefaultRole, r.s.data.storageMembers[storageMemberKey{id, user}].Role)
		if role != domain.ProjectRoleNone {
			roles[id] = role
		}
	}

	return roles, nil
}
