package port

import (
	"context"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

// UserService is the driving port for user use cases. Users are created by
// logging in, so there is no Create.
type UserService interface {
	List(ctx context.Context) ([]domain.User, error)
}

// UserRepository is the driven port for persisting users.
//
// Create returns domain.ErrUserIdentityTaken when issuer and subject are
// already in use. Update stores everything but EmailNotifications, which
// only SetEmailNotifications changes, so a sign-in cannot undo a choice
// made meanwhile. Get, GetByIdentity, Update and SetEmailNotifications
// return domain.ErrUserNotFound. List
// and ListByIssuer order by display name. GetMany ignores unknown IDs.
type UserRepository interface {
	Create(ctx context.Context, user domain.User) error
	Update(ctx context.Context, user domain.User) error
	SetEmailNotifications(ctx context.Context, id domain.UserID, on bool) error
	Get(ctx context.Context, id domain.UserID) (domain.User, error)
	GetByIdentity(ctx context.Context, issuer, subject string) (domain.User, error)
	GetMany(ctx context.Context, ids []domain.UserID) ([]domain.User, error)
	List(ctx context.Context) ([]domain.User, error)
	ListByIssuer(ctx context.Context, issuer string) ([]domain.User, error)
}
