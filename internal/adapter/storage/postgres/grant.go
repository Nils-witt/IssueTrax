package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/adapter/storage/postgres/sqlc"
	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that GrantRepository satisfies the driven port.
var _ port.ServiceAccountGrantRepository = (*GrantRepository)(nil)

// GrantRepository implements port.ServiceAccountGrantRepository.
type GrantRepository struct{ db *DB }

// NewGrantRepository returns a GrantRepository on db.
func NewGrantRepository(db *DB) *GrantRepository { return &GrantRepository{db: db} }

// GetMany returns the grants of accounts; missing ones are the zero Grant.
func (r *GrantRepository) GetMany(ctx context.Context, accounts []domain.UserID) (map[domain.UserID]domain.Grant, error) {
	ids := make([]uuid.UUID, 0, len(accounts))
	for _, id := range accounts {
		ids = append(ids, uuid.UUID(id))
	}

	rows, err := r.db.queries(ctx).GetServiceAccountGrants(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("select service account grants: %w", err)
	}

	grants := make(map[domain.UserID]domain.Grant, len(accounts))
	for _, id := range accounts {
		grants[id] = domain.Grant{}
	}

	for _, row := range rows {
		grants[domain.UserID(row.UserID)] = toGrant(grantColumns{
			allScopes: row.AllScopes, scopes: row.Scopes, allProjects: row.AllProjects, projects: row.Projects,
			allStorages: row.AllStorages, storages: row.Storages,
		})
	}

	return grants, nil
}

// Put creates or replaces the grant of account.
func (r *GrantRepository) Put(ctx context.Context, account domain.UserID, g domain.Grant) error {
	err := r.db.queries(ctx).PutServiceAccountGrant(ctx, sqlc.PutServiceAccountGrantParams{
		UserID:      uuid.UUID(account),
		AllScopes:   g.AllScopes,
		Scopes:      scopeStrings(g.Scopes),
		AllProjects: g.AllProjects,
		Projects:    projectStrings(g.Projects),
		AllStorages: g.AllStorages,
		Storages:    storageUUIDs(g.Storages),
	})
	if err != nil {
		return fmt.Errorf("upsert service account grant: %w", err)
	}

	return nil
}

// grantColumns are the columns a grant is stored in.
type grantColumns struct {
	allScopes   bool
	scopes      []string
	allProjects bool
	projects    []string
	allStorages bool
	storages    []uuid.UUID
}

// toGrant rebuilds a stored grant. Stored grants were normalized when they
// were made, so they are taken as they are.
func toGrant(c grantColumns) domain.Grant {
	g := domain.Grant{AllScopes: c.allScopes, AllProjects: c.allProjects, AllStorages: c.allStorages}

	if !c.allScopes {
		g.Scopes = make([]domain.Scope, 0, len(c.scopes))
		for _, s := range c.scopes {
			g.Scopes = append(g.Scopes, domain.Scope(s))
		}
	}

	if !c.allProjects {
		g.Projects = make([]domain.ProjectKey, 0, len(c.projects))
		for _, p := range c.projects {
			g.Projects = append(g.Projects, domain.ProjectKey(p))
		}
	}

	if !c.allStorages {
		g.Storages = make([]domain.StorageID, 0, len(c.storages))
		for _, id := range c.storages {
			g.Storages = append(g.Storages, domain.StorageID(id))
		}
	}

	return g
}

func scopeStrings(scopes []domain.Scope) []string {
	r := make([]string, 0, len(scopes))
	for _, s := range scopes {
		r = append(r, string(s))
	}

	return r
}

func projectStrings(keys []domain.ProjectKey) []string {
	r := make([]string, 0, len(keys))
	for _, k := range keys {
		r = append(r, string(k))
	}

	return r
}

func storageUUIDs(ids []domain.StorageID) []uuid.UUID {
	r := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		r = append(r, uuid.UUID(id))
	}

	return r
}

// storageAccessParams turns access into the all_storages / storage_ids
// query parameters.
func storageAccessParams(access domain.StorageAccess) (all bool, ids []uuid.UUID) {
	if access.All() {
		return true, []uuid.UUID{}
	}

	return false, storageUUIDs(access.Roots())
}

// accessParams turns access into the all_projects / project_keys query
// parameters.
func accessParams(access domain.ProjectAccess) (all bool, keys []string) {
	if access.All() {
		return true, []string{}
	}

	return false, projectStrings(access.Keys())
}
