package postgres //nolint:dupl // project_member.go is the same for projects

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"nilswitt.dev/issuetrax/internal/adapter/storage/postgres/sqlc"
	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that StorageMemberRepository satisfies the driven port.
var _ port.StorageMemberRepository = (*StorageMemberRepository)(nil)

// StorageMemberRepository implements port.StorageMemberRepository.
type StorageMemberRepository struct{ db *DB }

// NewStorageMemberRepository returns a StorageMemberRepository on db.
func NewStorageMemberRepository(db *DB) *StorageMemberRepository {
	return &StorageMemberRepository{db: db}
}

// Get returns user's membership in storage.
//
//nolint:dupl // TagRepository.Get is the same lookup for another table
func (r *StorageMemberRepository) Get(ctx context.Context, storage domain.StorageID, user domain.UserID) (domain.StorageMember, error) {
	row, err := r.db.queries(ctx).GetStorageMember(ctx, sqlc.GetStorageMemberParams{
		StorageID: uuid.UUID(storage), UserID: uuid.UUID(user),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.StorageMember{}, domain.ErrStorageMemberNotFound
	}

	if err != nil {
		return domain.StorageMember{}, fmt.Errorf("select storage member: %w", err)
	}

	return toStorageMember(row), nil
}

// List returns the members of storage.
func (r *StorageMemberRepository) List(ctx context.Context, storage domain.StorageID) ([]domain.StorageMember, error) {
	rows, err := r.db.queries(ctx).ListStorageMembers(ctx, uuid.UUID(storage))
	if err != nil {
		return nil, fmt.Errorf("select storage members: %w", err)
	}

	members := make([]domain.StorageMember, 0, len(rows))
	for _, row := range rows {
		members = append(members, toStorageMember(row))
	}

	return members, nil
}

// Put creates or replaces a membership, keeping the original CreatedAt.
func (r *StorageMemberRepository) Put(ctx context.Context, m domain.StorageMember) error {
	err := r.db.queries(ctx).PutStorageMember(ctx, sqlc.PutStorageMemberParams{
		StorageID: uuid.UUID(m.Storage),
		UserID:    uuid.UUID(m.User),
		Role:      string(m.Role),
		CreatedAt: m.CreatedAt,
	})

	switch {
	case isForeignKeyViolation(err, "storage_members_storage_id_fkey"):
		return domain.ErrStorageNotFound
	case isForeignKeyViolation(err, "storage_members_user_id_fkey"):
		return domain.ErrUserNotFound
	case err != nil:
		return fmt.Errorf("upsert storage member: %w", err)
	}

	return nil
}

// Delete removes a membership; unknown ones are ignored.
func (r *StorageMemberRepository) Delete(ctx context.Context, storage domain.StorageID, user domain.UserID) error {
	err := r.db.queries(ctx).DeleteStorageMember(ctx, sqlc.DeleteStorageMemberParams{
		StorageID: uuid.UUID(storage), UserID: uuid.UUID(user),
	})
	if err != nil {
		return fmt.Errorf("delete storage member: %w", err)
	}

	return nil
}

// DirectRoles returns user's role given directly on every storage where it
// is not none.
func (r *StorageMemberRepository) DirectRoles(
	ctx context.Context, user domain.UserID,
) (map[domain.StorageID]domain.ProjectRole, error) {
	rows, err := r.db.queries(ctx).GetStorageRolesOfUser(ctx, uuid.UUID(user))
	if err != nil {
		return nil, fmt.Errorf("select storage roles: %w", err)
	}

	roles := make(map[domain.StorageID]domain.ProjectRole, len(rows))

	for _, row := range rows {
		role := domain.EffectiveProjectRole(domain.ProjectRole(row.DefaultRole), domain.ProjectRole(row.MemberRole))
		if role != domain.ProjectRoleNone {
			roles[domain.StorageID(row.ID)] = role
		}
	}

	return roles, nil
}

func toStorageMember(row sqlc.StorageMember) domain.StorageMember {
	return domain.StorageMember{
		Storage:   domain.StorageID(row.StorageID),
		User:      domain.UserID(row.UserID),
		Role:      domain.ProjectRole(row.Role),
		CreatedAt: row.CreatedAt.UTC(),
	}
}
