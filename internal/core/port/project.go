package port

import (
	"context"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

// CreateProjectInput carries the data for a new project.
type CreateProjectInput struct {
	Key         string
	Name        string
	Description string
	// DefaultRole defaults to domain.DefaultProjectRole when empty.
	DefaultRole string
}

// UpdateProjectInput is a partial update; nil fields stay unchanged. The key
// is immutable and therefore absent.
type UpdateProjectInput struct {
	Name        *string
	Description *string
	// DefaultRole may only be changed by people (else
	// domain.ErrSessionRequired).
	DefaultRole *string
}

// ProjectMemberView is a project member with the member's user resolved.
type ProjectMemberView struct {
	domain.ProjectMember
	User domain.User
}

// ProjectService is the driving port for project use cases.
//
// Who may call which method is decided by the caller (the inbound adapter
// checks the caller's domain.Grant); the service only refuses changes to
// who may do what from service accounts (domain.ErrSessionRequired).
type ProjectService interface {
	// Create adds a project. A person who creates one becomes its maintainer.
	Create(ctx context.Context, actor domain.User, in CreateProjectInput) (domain.Project, error)
	Get(ctx context.Context, key domain.ProjectKey) (domain.Project, error)
	// List returns one page of the projects within access.
	List(ctx context.Context, access domain.ProjectAccess, page domain.PageRequest) (domain.Page[domain.Project], error)
	Update(ctx context.Context, actor domain.User, key domain.ProjectKey, in UpdateProjectInput) (domain.Project, error)
	// ListMembers returns the members of a project ordered by display name.
	ListMembers(ctx context.Context, key domain.ProjectKey) ([]ProjectMemberView, error)
	// SetMember gives user role in the project, replacing an earlier one.
	// user must be a person (else a validation error on "userId").
	SetMember(ctx context.Context, actor domain.User, key domain.ProjectKey, user domain.UserID, role string) (ProjectMemberView, error)
	// RemoveMember takes away user's membership; the default role still
	// applies. Removing a non-member is fine.
	RemoveMember(ctx context.Context, actor domain.User, key domain.ProjectKey, user domain.UserID) error
}

// ProjectRepository is the driven port for persisting projects.
//
// Create returns domain.ErrProjectKeyTaken or domain.ErrProjectNameTaken on
// clashes (names compare case-insensitively); Update returns
// domain.ErrProjectNameTaken. GetByKey returns domain.ErrProjectNotFound.
// List returns only projects within access (Total counts those too) and
// orders by lower(name), then ID. AllocateIssueNumber returns the next
// per-project issue number and must run inside a transaction so the number
// is released again if the issue is not created. GetMany returns the known
// projects among ids in no particular order and skips unknown ones.
type ProjectRepository interface {
	Create(ctx context.Context, project domain.Project) error
	Update(ctx context.Context, project domain.Project) error
	GetByKey(ctx context.Context, key domain.ProjectKey) (domain.Project, error)
	GetMany(ctx context.Context, ids []domain.ProjectID) ([]domain.Project, error)
	List(ctx context.Context, access domain.ProjectAccess, page domain.PageRequest) (domain.Page[domain.Project], error)
	AllocateIssueNumber(ctx context.Context, project domain.ProjectID) (int64, error)
}

// ProjectMemberRepository is the driven port for persisting who may do what
// in projects.
//
// Get returns domain.ErrProjectMemberNotFound. List returns a project's
// members in no particular order. Put creates or replaces the membership
// (keeping CreatedAt of an existing one). Delete ignores unknown members.
// EffectiveRoles returns, for every project, the higher of its default role
// and user's membership role, leaving out projects where that is
// domain.ProjectRoleNone.
//
//nolint:dupl // StorageMemberRepository is the same for storages
type ProjectMemberRepository interface {
	Get(ctx context.Context, project domain.ProjectID, user domain.UserID) (domain.ProjectMember, error)
	List(ctx context.Context, project domain.ProjectID) ([]domain.ProjectMember, error)
	Put(ctx context.Context, member domain.ProjectMember) error
	Delete(ctx context.Context, project domain.ProjectID, user domain.UserID) error
	EffectiveRoles(ctx context.Context, user domain.UserID) (map[domain.ProjectKey]domain.ProjectRole, error)
}
