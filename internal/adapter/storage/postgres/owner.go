package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/adapter/storage/postgres/sqlc"
	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that OwnerRepository satisfies the driven port.
var _ port.ServiceAccountOwnerRepository = (*OwnerRepository)(nil)

// OwnerRepository implements port.ServiceAccountOwnerRepository.
type OwnerRepository struct{ db *DB }

// NewOwnerRepository returns an OwnerRepository on db.
func NewOwnerRepository(db *DB) *OwnerRepository { return &OwnerRepository{db: db} }

// GetMany returns the owners of accounts, omitting accounts without one.
func (r *OwnerRepository) GetMany(ctx context.Context, accounts []domain.UserID) (map[domain.UserID]domain.UserID, error) {
	owners := make(map[domain.UserID]domain.UserID, len(accounts))
	if len(accounts) == 0 {
		return owners, nil
	}

	rows, err := r.db.queries(ctx).GetServiceAccountOwners(ctx, uuids(accounts))
	if err != nil {
		return nil, fmt.Errorf("select service account owners: %w", err)
	}

	for _, row := range rows {
		owners[domain.UserID(row.AccountID)] = domain.UserID(row.OwnerID)
	}

	return owners, nil
}

// Put records owner as the owner of account.
func (r *OwnerRepository) Put(ctx context.Context, account, owner domain.UserID) error {
	err := r.db.queries(ctx).PutServiceAccountOwner(ctx, sqlc.PutServiceAccountOwnerParams{
		AccountID: uuid.UUID(account), OwnerID: uuid.UUID(owner),
	})
	if isForeignKeyViolation(err, "service_account_owners_account_id_fkey") ||
		isForeignKeyViolation(err, "service_account_owners_owner_id_fkey") {
		return domain.ErrUserNotFound
	}

	if err != nil {
		return fmt.Errorf("upsert service account owner: %w", err)
	}

	return nil
}
