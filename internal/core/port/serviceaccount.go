package port

import (
	"context"
	"time"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

// ServiceAccountService is the driving port for managing service accounts
// ("bot-<name>" users) and their API keys. Changes are made by people: an
// actor that is itself a service account gets domain.ErrSessionRequired.
// The person who creates an account owns it; only the owner and admins may
// change its grant and keys (else domain.ErrServiceAccountOwnerRequired).
type ServiceAccountService interface {
	// List returns all service accounts with their grants, ordered by
	// display name.
	List(ctx context.Context) ([]domain.ServiceAccount, error)
	// Create adds the service account "bot-<name>", owned by actor, with an
	// empty grant. A taken name returns domain.ErrServiceAccountNameTaken.
	Create(ctx context.Context, actor domain.User, name string) (domain.ServiceAccount, error)
	// SetGrant replaces what account may do. Every listed project must
	// exist (else a validation error with "projects.<i>": FieldUnknown),
	// and grant may not reach beyond what actorGrant (what the actor may do
	// themselves) allows (see domain.Grant.CheckGrantableBy). Keys granted
	// more than the new grant keep their grant but are limited by it.
	SetGrant(
		ctx context.Context, actor domain.User, actorGrant domain.Grant, account domain.UserID, grant domain.Grant,
	) (domain.ServiceAccount, error)
	// ListKeys returns the keys (without tokens) of a service account,
	// newest first.
	ListKeys(ctx context.Context, account domain.UserID) ([]domain.APIKey, error)
	// CreateKey issues a key for account that may do what grant allows.
	// grant must lie within the account's grant (see domain.Grant.CheckWithin).
	// The returned token is the only copy; it cannot be retrieved later.
	CreateKey(
		ctx context.Context, actor domain.User, account domain.UserID, name string, expiresAt *time.Time, grant domain.Grant,
	) (domain.APIKey, string, error)
	// RevokeKey revokes a key of account. Revoking twice is fine.
	RevokeKey(ctx context.Context, actor domain.User, account domain.UserID, key domain.APIKeyID) (domain.APIKey, error)
}

// APIKeyRepository is the driven port for persisting API keys.
//
// Get and GetByHash return domain.ErrAPIKeyNotFound. ListByUser orders by
// creation time, newest first.
//
// TouchLastUsed records that a key was used at the given time; unknown and
// revoked keys are left alone, and it never changes the revocation. Revoke
// marks a key revoked at the given time unless it already is, and returns
// when it was revoked (the earlier time for a key revoked before); unknown
// keys return domain.ErrAPIKeyNotFound. Keeping the two apart makes a
// revocation final even while the key is in use.
type APIKeyRepository interface {
	Create(ctx context.Context, key domain.APIKey) error
	Get(ctx context.Context, id domain.APIKeyID) (domain.APIKey, error)
	GetByHash(ctx context.Context, tokenHash []byte) (domain.APIKey, error)
	ListByUser(ctx context.Context, user domain.UserID) ([]domain.APIKey, error)
	TouchLastUsed(ctx context.Context, id domain.APIKeyID, at time.Time) error
	Revoke(ctx context.Context, id domain.APIKeyID, at time.Time) (time.Time, error)
}

// ServiceAccountGrantRepository is the driven port for persisting what
// service accounts are granted.
//
// GetMany returns the zero domain.Grant for accounts that were never
// granted anything. Put creates or replaces the grant of account.
type ServiceAccountGrantRepository interface {
	GetMany(ctx context.Context, accounts []domain.UserID) (map[domain.UserID]domain.Grant, error)
	Put(ctx context.Context, account domain.UserID, grant domain.Grant) error
}

// ServiceAccountOwnerRepository is the driven port for persisting who owns
// (created) each service account.
//
// GetMany omits accounts without a recorded owner. Put records owner as the
// owner of account.
type ServiceAccountOwnerRepository interface {
	GetMany(ctx context.Context, accounts []domain.UserID) (map[domain.UserID]domain.UserID, error)
	Put(ctx context.Context, account, owner domain.UserID) error
}
