package port

import (
	"context"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

// CreateStorageInput carries the data for a new storage. A nil ParentID
// creates a root storage.
type CreateStorageInput struct {
	Name     string
	ParentID *domain.StorageID
	// DefaultRole defaults to domain.DefaultProjectRole for a root storage
	// and to domain.ProjectRoleNone (inherit only) for a child. Only people
	// may set it (else domain.ErrSessionRequired).
	DefaultRole string
}

// UpdateStorageInput is a partial update; nil fields stay unchanged. Parent
// moves the storage (a nil Parent.ID makes it a root).
type UpdateStorageInput struct {
	Name   *string
	Parent *domain.StorageParentChange
	// DefaultRole may only be changed by people (else
	// domain.ErrSessionRequired).
	DefaultRole *string
}

// StorageView is a storage together with what the caller may do in it.
type StorageView struct {
	domain.StorageListItem

	// Role is the caller's role in the storage (see domain.Grant.StorageRoleIn).
	Role domain.ProjectRole
}

// StorageMemberView is a storage member with the member's user resolved.
type StorageMemberView struct {
	domain.StorageMember

	User domain.User
}

// StorageService is the driving port for storage use cases. Storages are
// never deleted, so there is no Delete.
//
// Every method checks the caller's grant against the storage's roles:
// storages the caller does not reach are not found
// (domain.ErrStorageNotFound); reading needs viewer, creating children
// editor (on the parent), renaming, moving and managing members maintainer
// (on the storage, plus editor on a new parent), else
// domain.ErrStorageRoleRequired. Root storages may be created and storages
// moved to the root by callers for which domain.Grant.MayCreateRootStorages
// holds. Changes to who may do what are refused for service accounts
// (domain.ErrSessionRequired).
type StorageService interface {
	// Create adds a storage. A person who creates a root storage becomes
	// its maintainer.
	Create(ctx context.Context, actor domain.User, grant domain.Grant, in CreateStorageInput) (StorageView, error)
	Get(ctx context.Context, grant domain.Grant, id domain.StorageID) (StorageView, error)
	// List returns one page of parent's direct children ordered by name; a
	// nil parent lists the topmost storages the caller reaches (the roots
	// for callers who reach every storage).
	List(ctx context.Context, grant domain.Grant, parent *domain.StorageID, page domain.PageRequest) (domain.Page[StorageView], error)
	Update(ctx context.Context, actor domain.User, grant domain.Grant, id domain.StorageID, in UpdateStorageInput) (StorageView, error)
	// ListMembers returns the members of a storage (not those inherited
	// from its ancestors) ordered by display name.
	ListMembers(ctx context.Context, grant domain.Grant, id domain.StorageID) ([]StorageMemberView, error)
	// SetMember gives user role in the storage and its subtree, replacing
	// an earlier one. user must be a person (else a validation error on
	// "userId").
	SetMember(
		ctx context.Context, actor domain.User, grant domain.Grant, id domain.StorageID, user domain.UserID, role string,
	) (StorageMemberView, error)
	// RemoveMember takes away user's membership; default and inherited
	// roles still apply. Removing a non-member is fine.
	RemoveMember(ctx context.Context, actor domain.User, grant domain.Grant, id domain.StorageID, user domain.UserID) error
}

// StorageRepository is the driven port for persisting storages.
//
// Create and Update return domain.ErrStorageNameTaken when a sibling (a
// storage with the same parent, roots included) already has the name,
// compared case-insensitively. Get returns domain.ErrStorageNotFound.
// ListChildren returns parent's children within access, or for a nil parent
// the topmost storages within access (those whose parent is not within
// access), and orders by lower(name), then ID. Get and ListChildren fill
// ChildCount and ItemCount (live items of any kind kept directly in it).
// Paths returns, for each known storage among ids, its ancestors from the
// root down followed by itself; unknown ones are left out. IsDescendant
// reports whether candidate lies in ancestor's subtree, excluding ancestor
// itself. LockTree serializes tree moves until the surrounding transaction
// ends, so concurrent moves cannot form a cycle.
type StorageRepository interface {
	Create(ctx context.Context, storage domain.Storage) error
	Update(ctx context.Context, storage domain.Storage) error
	Get(ctx context.Context, id domain.StorageID) (domain.StorageListItem, error)
	ListChildren(
		ctx context.Context, parent *domain.StorageID, access domain.StorageAccess, page domain.PageRequest,
	) (domain.Page[domain.StorageListItem], error)
	Paths(ctx context.Context, ids []domain.StorageID) (map[domain.StorageID][]domain.StorageID, error)
	IsDescendant(ctx context.Context, ancestor, candidate domain.StorageID) (bool, error)
	LockTree(ctx context.Context) error
}

// StorageMemberRepository is the driven port for persisting who may do what
// in storages.
//
// Get returns domain.ErrStorageMemberNotFound. List returns a storage's
// members in no particular order. Put creates or replaces the membership
// (keeping CreatedAt of an existing one). Delete ignores unknown members.
// DirectRoles returns, for every storage, the higher of its default role
// and user's membership role there, leaving out storages where that is
// domain.ProjectRoleNone; inheritance is applied by the caller.
//
//nolint:dupl // ProjectMemberRepository is the same for projects
type StorageMemberRepository interface {
	Get(ctx context.Context, storage domain.StorageID, user domain.UserID) (domain.StorageMember, error)
	List(ctx context.Context, storage domain.StorageID) ([]domain.StorageMember, error)
	Put(ctx context.Context, member domain.StorageMember) error
	Delete(ctx context.Context, storage domain.StorageID, user domain.UserID) error
	DirectRoles(ctx context.Context, user domain.UserID) (map[domain.StorageID]domain.ProjectRole, error)
}
