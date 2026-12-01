package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that BotService satisfies the driving port.
var _ port.ServiceAccountService = (*BotService)(nil)

// apiKeyDisplayChars is how many token characters after the "itx_" prefix
// are kept in APIKey.Prefix to help people tell keys apart.
const apiKeyDisplayChars = 8

// BotService implements port.ServiceAccountService: it manages service
// accounts ("bot-<name>" users) and their API keys.
type BotService struct {
	repos Repositories
	opts  options
}

// NewBotService returns a BotService backed by repos.
func NewBotService(repos Repositories, opts ...Option) *BotService {
	return &BotService{repos: repos, opts: newOptions(opts)}
}

// List returns all service accounts with their grants, ordered by display
// name.
func (s *BotService) List(ctx context.Context) ([]domain.ServiceAccount, error) {
	users, err := s.repos.Users.ListByIssuer(ctx, domain.ServiceAccountIssuer)
	if err != nil {
		return nil, fmt.Errorf("list service accounts: %w", err)
	}

	ids := make([]domain.UserID, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}

	grants, err := s.repos.Grants.GetMany(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("get service account grants: %w", err)
	}

	owners, err := s.repos.Owners.GetMany(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("get service account owners: %w", err)
	}

	accounts := make([]domain.ServiceAccount, 0, len(users))
	for _, u := range users {
		accounts = append(accounts, domain.ServiceAccount{User: u, Grant: grants[u.ID], Owner: ownerOf(owners, u.ID)})
	}

	return accounts, nil
}

// Create adds the service account "bot-<name>".
func (s *BotService) Create(ctx context.Context, actor domain.User, name string) (domain.ServiceAccount, error) {
	if actor.IsServiceAccount() {
		return domain.ServiceAccount{}, domain.ErrSessionRequired
	}

	user, err := domain.NewServiceAccount(domain.UserID(s.opts.newID()), name, s.opts.now())
	if err != nil {
		return domain.ServiceAccount{}, err
	}

	err = s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := s.repos.Users.Create(ctx, user)
		if errors.Is(err, domain.ErrUserIdentityTaken) {
			return domain.ErrServiceAccountNameTaken
		}

		if err != nil {
			return fmt.Errorf("create service account: %w", err)
		}

		if err := s.repos.Owners.Put(ctx, user.ID, actor.ID); err != nil {
			return fmt.Errorf("store service account owner: %w", err)
		}

		changes := domain.AuditChanges{}
		changes.Initial("name", user.DisplayName)

		return record(ctx, s.repos, s.opts, auditEvent{
			actor: &actor.ID, action: domain.AuditServiceAccountCreate, changes: changes,
			targetType: domain.AuditTargetServiceAccount, targetID: user.ID.String(), targetLabel: user.DisplayName,
		})
	})
	if err != nil {
		return domain.ServiceAccount{}, err
	}

	return domain.ServiceAccount{User: user, Owner: &actor.ID}, nil
}

// SetGrant replaces what account may do, within what the actor may do
// themselves (actorGrant).
func (s *BotService) SetGrant(
	ctx context.Context, actor domain.User, actorGrant domain.Grant, account domain.UserID, grant domain.Grant,
) (domain.ServiceAccount, error) {
	if actor.IsServiceAccount() {
		return domain.ServiceAccount{}, domain.ErrSessionRequired
	}

	var result domain.ServiceAccount

	err := s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		current, err := s.manageable(ctx, actor, account)
		if err != nil {
			return err
		}

		if err := s.checkGrantRefs(ctx, grant); err != nil {
			return err
		}

		if err := s.checkGrantable(ctx, actorGrant, grant); err != nil {
			return err
		}

		old, owner := current.Grant, current.User
		result = domain.ServiceAccount{User: owner, Grant: grant, Owner: current.Owner}

		if old.Equal(grant) {
			return nil
		}

		if err := s.repos.Grants.Put(ctx, account, grant); err != nil {
			return fmt.Errorf("store service account grant: %w", err)
		}

		changes := domain.AuditChanges{}
		changes.Set("grant", old.String(), grant.String())

		return record(ctx, s.repos, s.opts, auditEvent{
			actor: &actor.ID, action: domain.AuditServiceAccountGrant, changes: changes,
			targetType: domain.AuditTargetServiceAccount, targetID: owner.ID.String(), targetLabel: owner.DisplayName,
		})
	})
	if err != nil {
		return domain.ServiceAccount{}, err
	}

	return result, nil
}

// ListKeys returns the keys of a service account, newest first.
func (s *BotService) ListKeys(ctx context.Context, account domain.UserID) ([]domain.APIKey, error) {
	if _, err := s.account(ctx, account); err != nil {
		return nil, err
	}

	keys, err := s.repos.APIKeys.ListByUser(ctx, account)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}

	return keys, nil
}

// CreateKey issues a new key for account and returns it with its token.
func (s *BotService) CreateKey(
	ctx context.Context, actor domain.User, account domain.UserID, name string, expiresAt *time.Time, grant domain.Grant,
) (domain.APIKey, string, error) {
	if actor.IsServiceAccount() {
		return domain.APIKey{}, "", domain.ErrSessionRequired
	}

	current, err := s.manageable(ctx, actor, account)
	if err != nil {
		return domain.APIKey{}, "", err
	}

	owner, accountGrant := current.User, current.Grant

	if err := grant.CheckWithin(accountGrant); err != nil {
		return domain.APIKey{}, "", err
	}

	if err := s.checkGrantRefs(ctx, grant); err != nil {
		return domain.APIKey{}, "", err
	}

	token := domain.APIKeyTokenPrefix + randomToken()
	prefix := token[:len(domain.APIKeyTokenPrefix)+apiKeyDisplayChars]

	key, err := domain.NewAPIKey(
		domain.APIKeyID(s.opts.newID()), account, name, hashToken(token), prefix, grant, actor.ID, expiresAt, s.opts.now(),
	)
	if err != nil {
		return domain.APIKey{}, "", err
	}

	err = s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repos.APIKeys.Create(ctx, key); err != nil {
			return fmt.Errorf("create api key: %w", err)
		}

		changes := domain.AuditChanges{}
		changes.Initial("name", key.Name)
		changes.Initial("prefix", key.Prefix)
		changes.Initial("grant", key.Grant.String())

		if key.ExpiresAt != nil {
			changes.Initial("expiresAt", key.ExpiresAt.UTC().Format(time.RFC3339))
		}

		return record(ctx, s.repos, s.opts, apiKeyEvent(actor, domain.AuditAPIKeyCreate, owner, key, changes))
	})
	if err != nil {
		return domain.APIKey{}, "", err
	}

	return key, token, nil
}

// RevokeKey revokes a key of account.
func (s *BotService) RevokeKey(
	ctx context.Context, actor domain.User, account domain.UserID, id domain.APIKeyID,
) (domain.APIKey, error) {
	if actor.IsServiceAccount() {
		return domain.APIKey{}, domain.ErrSessionRequired
	}

	var key domain.APIKey

	err := s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error

		key, err = s.repos.APIKeys.Get(ctx, id)
		if err != nil {
			return fmt.Errorf("get api key: %w", err)
		}

		if key.UserID != account {
			return domain.ErrAPIKeyNotFound
		}

		current, err := s.manageable(ctx, actor, account)
		if err != nil {
			return err
		}

		if key.Revoked() {
			return nil
		}

		revokedAt, err := s.repos.APIKeys.Revoke(ctx, key.ID, s.opts.now())
		if err != nil {
			return fmt.Errorf("revoke api key: %w", err)
		}

		key.RevokedAt = &revokedAt

		return record(ctx, s.repos, s.opts, apiKeyEvent(actor, domain.AuditAPIKeyRevoke, current.User, key, nil))
	})
	if err != nil {
		return domain.APIKey{}, err
	}

	return key, nil
}

// account loads a service account; people and unknown IDs are not found.
func (s *BotService) account(ctx context.Context, id domain.UserID) (domain.User, error) {
	user, err := s.repos.Users.Get(ctx, id)

	switch {
	case errors.Is(err, domain.ErrUserNotFound), err == nil && !user.IsServiceAccount():
		return domain.User{}, domain.ErrServiceAccountNotFound
	case err != nil:
		return domain.User{}, fmt.Errorf("get service account: %w", err)
	}

	return user, nil
}

// manageable loads a service account with its grant and owner, and fails
// with domain.ErrServiceAccountOwnerRequired unless actor may manage it.
func (s *BotService) manageable(ctx context.Context, actor domain.User, id domain.UserID) (domain.ServiceAccount, error) {
	user, err := s.account(ctx, id)
	if err != nil {
		return domain.ServiceAccount{}, err
	}

	grants, err := s.repos.Grants.GetMany(ctx, []domain.UserID{id})
	if err != nil {
		return domain.ServiceAccount{}, fmt.Errorf("get service account grant: %w", err)
	}

	owners, err := s.repos.Owners.GetMany(ctx, []domain.UserID{id})
	if err != nil {
		return domain.ServiceAccount{}, fmt.Errorf("get service account owner: %w", err)
	}

	account := domain.ServiceAccount{User: user, Grant: grants[id], Owner: ownerOf(owners, id)}

	// Reload the actor so a stale or forged Admin flag never counts.
	stored, err := s.repos.Users.Get(ctx, actor.ID)
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return domain.ServiceAccount{}, fmt.Errorf("get user %s: %w", actor.ID, err)
	}

	if err != nil || !account.ManageableBy(stored) {
		return domain.ServiceAccount{}, domain.ErrServiceAccountOwnerRequired
	}

	return account, nil
}

// checkGrantable fails unless the actor, who may do what actorGrant allows,
// may give a service account grant (see domain.Grant.CheckGrantableBy).
func (s *BotService) checkGrantable(ctx context.Context, actorGrant, grant domain.Grant) error {
	var paths map[domain.StorageID][]domain.StorageID

	if !grant.AllStorages && len(grant.Storages) > 0 {
		var err error

		paths, err = s.repos.Storages.Paths(ctx, grant.Storages)
		if err != nil {
			return fmt.Errorf("get granted storages: %w", err)
		}
	}

	return grant.CheckGrantableBy(actorGrant, paths)
}

// ownerOf returns the owner of account in owners, or nil.
func ownerOf(owners map[domain.UserID]domain.UserID, account domain.UserID) *domain.UserID {
	owner, ok := owners[account]
	if !ok {
		return nil
	}

	return &owner
}

// checkGrantRefs reports projects and storages named by grant that do not
// exist as "projects.<i>" and "storages.<i>": FieldUnknown.
func (s *BotService) checkGrantRefs(ctx context.Context, grant domain.Grant) error {
	fields := map[string]string{}

	if !grant.AllStorages && len(grant.Storages) > 0 {
		paths, err := s.repos.Storages.Paths(ctx, grant.Storages)
		if err != nil {
			return fmt.Errorf("get granted storages: %w", err)
		}

		for i, id := range grant.Storages {
			if _, ok := paths[id]; !ok {
				fields["storages."+strconv.Itoa(i)] = domain.FieldUnknown
			}
		}
	}

	projects := grant.Projects
	if grant.AllProjects {
		projects = nil
	}

	for i, key := range projects {
		_, err := s.repos.Projects.GetByKey(ctx, key)

		switch {
		case errors.Is(err, domain.ErrProjectNotFound):
			fields["projects."+strconv.Itoa(i)] = domain.FieldUnknown
		case err != nil:
			return fmt.Errorf("get project %s: %w", key, err)
		}
	}

	if len(fields) > 0 {
		return domain.NewValidationError(fields)
	}

	return nil
}

func apiKeyEvent(actor domain.User, action domain.AuditAction, owner domain.User, key domain.APIKey, changes domain.AuditChanges) auditEvent {
	return auditEvent{
		actor: &actor.ID, action: action, changes: changes,
		targetType: domain.AuditTargetAPIKey, targetID: key.ID.String(), targetLabel: owner.DisplayName + ": " + key.Name,
	}
}
