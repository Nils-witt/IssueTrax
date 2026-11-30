package postgres //nolint:dupl // storage_member.go is the same for storages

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

// Compile-time check that ProjectMemberRepository satisfies the driven port.
var _ port.ProjectMemberRepository = (*ProjectMemberRepository)(nil)

// ProjectMemberRepository implements port.ProjectMemberRepository.
type ProjectMemberRepository struct{ db *DB }

// NewProjectMemberRepository returns a ProjectMemberRepository on db.
func NewProjectMemberRepository(db *DB) *ProjectMemberRepository {
	return &ProjectMemberRepository{db: db}
}

// Get returns user's membership in project.
//
//nolint:dupl // TagRepository.Get is the same lookup for another table
func (r *ProjectMemberRepository) Get(ctx context.Context, project domain.ProjectID, user domain.UserID) (domain.ProjectMember, error) {
	row, err := r.db.queries(ctx).GetProjectMember(ctx, sqlc.GetProjectMemberParams{
		ProjectID: uuid.UUID(project), UserID: uuid.UUID(user),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ProjectMember{}, domain.ErrProjectMemberNotFound
	}

	if err != nil {
		return domain.ProjectMember{}, fmt.Errorf("select project member: %w", err)
	}

	return toProjectMember(row), nil
}

// List returns the members of project.
func (r *ProjectMemberRepository) List(ctx context.Context, project domain.ProjectID) ([]domain.ProjectMember, error) {
	rows, err := r.db.queries(ctx).ListProjectMembers(ctx, uuid.UUID(project))
	if err != nil {
		return nil, fmt.Errorf("select project members: %w", err)
	}

	members := make([]domain.ProjectMember, 0, len(rows))
	for _, row := range rows {
		members = append(members, toProjectMember(row))
	}

	return members, nil
}

// Put creates or replaces a membership, keeping the original CreatedAt.
func (r *ProjectMemberRepository) Put(ctx context.Context, m domain.ProjectMember) error {
	err := r.db.queries(ctx).PutProjectMember(ctx, sqlc.PutProjectMemberParams{
		ProjectID: uuid.UUID(m.Project),
		UserID:    uuid.UUID(m.User),
		Role:      string(m.Role),
		CreatedAt: m.CreatedAt,
	})

	switch {
	case isForeignKeyViolation(err, "project_members_project_id_fkey"):
		return domain.ErrProjectNotFound
	case isForeignKeyViolation(err, "project_members_user_id_fkey"):
		return domain.ErrUserNotFound
	case err != nil:
		return fmt.Errorf("upsert project member: %w", err)
	}

	return nil
}

// Delete removes a membership; unknown ones are ignored.
func (r *ProjectMemberRepository) Delete(ctx context.Context, project domain.ProjectID, user domain.UserID) error {
	err := r.db.queries(ctx).DeleteProjectMember(ctx, sqlc.DeleteProjectMemberParams{
		ProjectID: uuid.UUID(project), UserID: uuid.UUID(user),
	})
	if err != nil {
		return fmt.Errorf("delete project member: %w", err)
	}

	return nil
}

// EffectiveRoles returns user's role in every project they reach.
func (r *ProjectMemberRepository) EffectiveRoles(
	ctx context.Context, user domain.UserID,
) (map[domain.ProjectKey]domain.ProjectRole, error) {
	rows, err := r.db.queries(ctx).GetProjectRolesOfUser(ctx, uuid.UUID(user))
	if err != nil {
		return nil, fmt.Errorf("select project roles: %w", err)
	}

	roles := make(map[domain.ProjectKey]domain.ProjectRole, len(rows))

	for _, row := range rows {
		role := domain.EffectiveProjectRole(domain.ProjectRole(row.DefaultRole), domain.ProjectRole(row.MemberRole))
		if role != domain.ProjectRoleNone {
			roles[domain.ProjectKey(row.Key)] = role
		}
	}

	return roles, nil
}

func toProjectMember(row sqlc.ProjectMember) domain.ProjectMember {
	return domain.ProjectMember{
		Project:   domain.ProjectID(row.ProjectID),
		User:      domain.UserID(row.UserID),
		Role:      domain.ProjectRole(row.Role),
		CreatedAt: row.CreatedAt.UTC(),
	}
}
