package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that StorageService satisfies the driving port.
var _ port.StorageService = (*StorageService)(nil)

// StorageService implements port.StorageService.
type StorageService struct {
	repos Repositories
	opts  options
}

// NewStorageService returns a StorageService backed by repos.
func NewStorageService(repos Repositories, opts ...Option) *StorageService {
	return &StorageService{repos: repos, opts: newOptions(opts)}
}

// Create validates and stores a new storage under in.ParentID (or as a
// root). A person who creates a root storage becomes its maintainer. Like
// Update, only people may choose the default role (else
// domain.ErrSessionRequired): a key could otherwise open a new child of a
// closed storage to everyone.
func (s *StorageService) Create(
	ctx context.Context, actor domain.User, grant domain.Grant, in port.CreateStorageInput,
) (port.StorageView, error) {
	if in.DefaultRole != "" && actor.IsServiceAccount() {
		return port.StorageView{}, domain.ErrSessionRequired
	}

	now := s.opts.now()

	storage, err := domain.NewStorage(domain.NewStorageParams{
		ID:          domain.StorageID(s.opts.newID()),
		ParentID:    in.ParentID,
		Name:        in.Name,
		DefaultRole: in.DefaultRole,
		Now:         now,
	})
	if err != nil {
		return port.StorageView{}, err
	}

	var view port.StorageView

	err = s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		parentPath, err := s.checkNewParent(ctx, grant, storage.ParentID)
		if err != nil {
			return err
		}

		if err := s.repos.Storages.Create(ctx, storage); err != nil {
			return fmt.Errorf("create storage %q: %w", storage.Name, err)
		}

		changes := domain.AuditChanges{}
		changes.Initial("name", storage.Name)
		changes.Initial("parent", storage.ParentString())
		changes.Initial("defaultRole", string(storage.DefaultRole))

		memberRole := domain.ProjectRoleNone

		if storage.ParentID == nil && !actor.IsServiceAccount() {
			memberRole = domain.ProjectRoleMaintainer

			member := domain.StorageMember{Storage: storage.ID, User: actor.ID, Role: memberRole, CreatedAt: now}
			if err := s.repos.StorageMembers.Put(ctx, member); err != nil {
				return fmt.Errorf("add storage creator: %w", err)
			}

			changes.Initial(memberField(actor), string(member.Role))
		}

		role := grant.StorageRoleIn(slices.Concat(parentPath, []domain.StorageID{storage.ID}))
		if grant.StorageRoles != nil {
			role = higherRole(role, domain.EffectiveProjectRole(storage.DefaultRole, memberRole))
		}

		view = port.StorageView{Storage: storage, Role: role}

		return record(ctx, s.repos, s.opts, storageEvent(actor.ID, domain.AuditStorageCreate, storage, changes))
	})
	if err != nil {
		return port.StorageView{}, err
	}

	s.opts.notify(ctx, domain.Change{Kind: domain.ChangeStorages})

	return view, nil
}

// Get returns the storage with id.
func (s *StorageService) Get(ctx context.Context, grant domain.Grant, id domain.StorageID) (port.StorageView, error) {
	role, err := storageRole(ctx, s.repos, grant, id)
	if err != nil {
		return port.StorageView{}, err
	}

	item, err := s.repos.Storages.Get(ctx, id)
	if err != nil {
		return port.StorageView{}, fmt.Errorf("get storage %s: %w", id, err)
	}

	return port.StorageView{StorageListItem: item, Role: role}, nil
}

// List returns one page of parent's direct children (for a nil parent the
// topmost storages grant reaches), ordered by name. An unknown parent is
// not found.
func (s *StorageService) List(
	ctx context.Context, grant domain.Grant, parent *domain.StorageID, page domain.PageRequest,
) (domain.Page[port.StorageView], error) {
	parentRole := domain.ProjectRoleNone

	if parent != nil {
		var err error
		if parentRole, err = storageRole(ctx, s.repos, grant, *parent); err != nil {
			return domain.Page[port.StorageView]{}, err
		}
	}

	items, err := s.repos.Storages.ListChildren(ctx, parent, grant.StorageAccess(), page)
	if err != nil {
		return domain.Page[port.StorageView]{}, fmt.Errorf("list storages: %w", err)
	}

	views := make([]port.StorageView, 0, len(items.Items))

	for _, item := range items.Items {
		// Topmost storages have no reachable ancestors, and a child's
		// ancestors give it parentRole: only the storage's own role adds.
		role := higherRole(parentRole, grant.StorageRoleIn([]domain.StorageID{item.ID}))
		views = append(views, port.StorageView{StorageListItem: item, Role: role})
	}

	return domain.Page[port.StorageView]{Items: views, Total: items.Total, NextCursor: items.NextCursor}, nil
}

// Update renames and/or moves a storage or changes its default role.
// Moving it into its own subtree is rejected with domain.ErrStorageCycle.
func (s *StorageService) Update(
	ctx context.Context, actor domain.User, grant domain.Grant, id domain.StorageID, in port.UpdateStorageInput,
) (port.StorageView, error) {
	if in.DefaultRole != nil && actor.IsServiceAccount() {
		return port.StorageView{}, domain.ErrSessionRequired
	}

	var (
		view    port.StorageView
		changed bool
	)

	err := s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error

		view, changed, err = s.update(ctx, actor, grant, id, in)

		return err
	})
	if err != nil {
		return port.StorageView{}, err
	}

	if changed {
		s.opts.notify(ctx, domain.Change{Kind: domain.ChangeStorages})
	}

	return view, nil
}

// update is Update inside its transaction; it reports whether anything
// changed.
func (s *StorageService) update(
	ctx context.Context, actor domain.User, grant domain.Grant, id domain.StorageID, in port.UpdateStorageInput,
) (port.StorageView, bool, error) {
	if in.Parent != nil {
		// Taken before reading, so the subtree checked below cannot change
		// until this move is committed.
		if err := s.repos.Storages.LockTree(ctx); err != nil {
			return port.StorageView{}, false, fmt.Errorf("lock storage tree: %w", err)
		}
	}

	role, err := requireStorageRole(ctx, s.repos, grant, id, domain.ProjectRoleMaintainer)
	if err != nil {
		return port.StorageView{}, false, err
	}

	current, err := s.repos.Storages.Get(ctx, id)
	if err != nil {
		return port.StorageView{}, false, fmt.Errorf("get storage %s: %w", id, err)
	}

	storage := current.Storage
	before := storage

	changes := domain.StorageChanges{Name: in.Name, Parent: in.Parent, DefaultRole: in.DefaultRole}
	if err := storage.Apply(changes, s.opts.now()); err != nil {
		return port.StorageView{}, false, err
	}

	moved := before.ParentString() != storage.ParentString()
	if moved {
		if err := s.checkMove(ctx, grant, storage.ID, storage.ParentID); err != nil {
			return port.StorageView{}, false, err
		}
	}

	audit := domain.AuditChanges{}
	audit.Set("name", before.Name, storage.Name)
	audit.Set("parent", before.ParentString(), storage.ParentString())
	audit.Set("defaultRole", string(before.DefaultRole), string(storage.DefaultRole))

	current.Storage = storage
	view := port.StorageView{StorageListItem: current, Role: role}

	if len(audit) == 0 {
		return view, false, nil
	}

	if view.Role, err = s.store(ctx, actor, grant, storage, moved, audit); err != nil {
		return port.StorageView{}, false, err
	}

	return view, true, nil
}

// store saves a changed storage and records audit, returning grant's role
// in it afterwards (a move changes what is inherited).
func (s *StorageService) store(
	ctx context.Context, actor domain.User, grant domain.Grant, storage domain.Storage, moved bool, audit domain.AuditChanges,
) (domain.ProjectRole, error) {
	if err := s.repos.Storages.Update(ctx, storage); err != nil {
		return "", fmt.Errorf("update storage %s: %w", storage.ID, err)
	}

	// A storage moved to the root no longer inherits anything, so the
	// person who moved it keeps managing it, as if they had created it.
	if moved && storage.ParentID == nil && !actor.IsServiceAccount() {
		if err := s.keepMaintainer(ctx, actor, storage.ID, audit); err != nil {
			return "", err
		}
	}

	role, err := storageRole(ctx, s.repos, grant, storage.ID)
	if errors.Is(err, domain.ErrStorageNotFound) {
		role, err = domain.ProjectRoleNone, nil
	}

	if err != nil {
		return "", err
	}

	return role, record(ctx, s.repos, s.opts, storageEvent(actor.ID, domain.AuditStorageUpdate, storage, audit))
}

// ListMembers returns the members of a storage ordered by display name.
func (s *StorageService) ListMembers(ctx context.Context, grant domain.Grant, id domain.StorageID) ([]port.StorageMemberView, error) {
	if _, err := storageRole(ctx, s.repos, grant, id); err != nil {
		return nil, err
	}

	members, err := s.repos.StorageMembers.List(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list members of storage %s: %w", id, err)
	}

	views, err := withUsers(ctx, s.repos, "storage members", members,
		func(m domain.StorageMember) domain.UserID { return m.User },
		func(m domain.StorageMember, u domain.User) port.StorageMemberView {
			return port.StorageMemberView{StorageMember: m, User: u}
		})
	if err != nil {
		return nil, err
	}

	slices.SortFunc(views, func(a, b port.StorageMemberView) int { return compareUsers(a.User, b.User) })

	return views, nil
}

// SetMember gives a person a role in a storage and its subtree.
func (s *StorageService) SetMember(
	ctx context.Context, actor domain.User, grant domain.Grant, id domain.StorageID, userID domain.UserID, role string,
) (port.StorageMemberView, error) {
	if actor.IsServiceAccount() {
		return port.StorageMemberView{}, domain.ErrSessionRequired
	}

	var (
		view    port.StorageMemberView
		changed bool
	)

	err := s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := requireStorageRole(ctx, s.repos, grant, id, domain.ProjectRoleMaintainer); err != nil {
			return err
		}

		storage, err := s.repos.Storages.Get(ctx, id)
		if err != nil {
			return fmt.Errorf("get storage %s: %w", id, err)
		}

		member, err := domain.NewStorageMember(id, userID, role, s.opts.now())
		if err != nil {
			return err
		}

		user, err := memberUser(ctx, s.repos, userID)
		if err != nil {
			return err
		}

		before, err := s.repos.StorageMembers.Get(ctx, id, userID)

		switch {
		case err == nil:
			member.CreatedAt = before.CreatedAt
		case errors.Is(err, domain.ErrStorageMemberNotFound):
			before.Role = ""
		default:
			return fmt.Errorf("get member of storage %s: %w", id, err)
		}

		view = port.StorageMemberView{StorageMember: member, User: user}

		if before.Role == member.Role {
			return nil
		}

		if err := s.repos.StorageMembers.Put(ctx, member); err != nil {
			return fmt.Errorf("store member of storage %s: %w", id, err)
		}

		changed = true
		changes := domain.AuditChanges{}
		changes.Set(memberField(user), string(before.Role), string(member.Role))

		return record(ctx, s.repos, s.opts, storageEvent(actor.ID, domain.AuditStorageMember, storage.Storage, changes))
	})
	if err != nil {
		return port.StorageMemberView{}, err
	}

	if changed {
		s.opts.notify(ctx, domain.Change{Kind: domain.ChangeStorages})
	}

	return view, nil
}

// RemoveMember takes away a person's membership in a storage.
func (s *StorageService) RemoveMember(
	ctx context.Context, actor domain.User, grant domain.Grant, id domain.StorageID, userID domain.UserID,
) error {
	if actor.IsServiceAccount() {
		return domain.ErrSessionRequired
	}

	removed := false

	err := s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := requireStorageRole(ctx, s.repos, grant, id, domain.ProjectRoleMaintainer); err != nil {
			return err
		}

		before, err := s.repos.StorageMembers.Get(ctx, id, userID)
		if errors.Is(err, domain.ErrStorageMemberNotFound) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("get member of storage %s: %w", id, err)
		}

		storage, err := s.repos.Storages.Get(ctx, id)
		if err != nil {
			return fmt.Errorf("get storage %s: %w", id, err)
		}

		if err := s.repos.StorageMembers.Delete(ctx, id, userID); err != nil {
			return fmt.Errorf("remove member of storage %s: %w", id, err)
		}

		removed = true

		user, err := s.repos.Users.Get(ctx, userID)
		if err != nil {
			return fmt.Errorf("get member %s: %w", userID, err)
		}

		changes := domain.AuditChanges{}
		changes.Set(memberField(user), string(before.Role), "")

		return record(ctx, s.repos, s.opts, storageEvent(actor.ID, domain.AuditStorageMember, storage.Storage, changes))
	})
	if err != nil {
		return err
	}

	if removed {
		s.opts.notify(ctx, domain.Change{Kind: domain.ChangeStorages})
	}

	return nil
}

// keepMaintainer makes actor a maintainer of storage unless they already
// are one, recording it in audit.
func (s *StorageService) keepMaintainer(ctx context.Context, actor domain.User, storage domain.StorageID, audit domain.AuditChanges) error {
	before, err := s.repos.StorageMembers.Get(ctx, storage, actor.ID)

	switch {
	case err == nil && before.Role == domain.ProjectRoleMaintainer:
		return nil
	case errors.Is(err, domain.ErrStorageMemberNotFound):
		before.Role = ""
	case err != nil:
		return fmt.Errorf("get member of storage %s: %w", storage, err)
	}

	member := domain.StorageMember{Storage: storage, User: actor.ID, Role: domain.ProjectRoleMaintainer, CreatedAt: s.opts.now()}
	if err := s.repos.StorageMembers.Put(ctx, member); err != nil {
		return fmt.Errorf("add storage maintainer: %w", err)
	}

	audit.Set(memberField(actor), string(before.Role), string(member.Role))

	return nil
}

// checkNewParent checks that grant may put a storage under parent: as a
// root (nil parent) when it may create root storages, else as editor of
// the parent. It returns parent's path (nil for a root). A parent grant
// does not reach is reported like an unknown one,
// domain.ErrStorageParentNotFound.
func (s *StorageService) checkNewParent(ctx context.Context, grant domain.Grant, parent *domain.StorageID) ([]domain.StorageID, error) {
	if parent == nil {
		if !grant.MayCreateRootStorages() {
			return nil, domain.ErrStorageRoleRequired
		}

		return nil, nil
	}

	paths, err := s.repos.Storages.Paths(ctx, []domain.StorageID{*parent})
	if err != nil {
		return nil, fmt.Errorf("get parent storage %s: %w", parent, err)
	}

	path, ok := paths[*parent]
	role := grant.StorageRoleIn(path)

	switch {
	case !ok || role == domain.ProjectRoleNone:
		return nil, domain.ErrStorageParentNotFound
	case !role.AtLeast(domain.ProjectRoleEditor):
		return nil, domain.ErrStorageRoleRequired
	}

	return path, nil
}

// checkMove fails unless grant may move id under parent (nil for the root)
// and parent is not in id's subtree.
func (s *StorageService) checkMove(ctx context.Context, grant domain.Grant, id domain.StorageID, parent *domain.StorageID) error {
	if _, err := s.checkNewParent(ctx, grant, parent); err != nil {
		return err
	}

	if parent == nil {
		return nil
	}

	inSubtree, err := s.repos.Storages.IsDescendant(ctx, id, *parent)
	if err != nil {
		return fmt.Errorf("check storage subtree: %w", err)
	}

	if inSubtree {
		return domain.ErrStorageCycle
	}

	return nil
}

// storageRole returns what grant may do in storage id. Unknown storages
// and those grant does not reach are domain.ErrStorageNotFound.
func storageRole(ctx context.Context, repos Repositories, grant domain.Grant, id domain.StorageID) (domain.ProjectRole, error) {
	roles, err := storageRoles(ctx, repos, grant, []domain.StorageID{id})
	if err != nil {
		return "", err
	}

	role := roles[id]
	if role == domain.ProjectRoleNone || role == "" {
		return "", fmt.Errorf("get storage %s: %w", id, domain.ErrStorageNotFound)
	}

	return role, nil
}

// requireStorageRole is storageRole that also fails with
// domain.ErrStorageRoleRequired unless the role is at least need.
func requireStorageRole(
	ctx context.Context, repos Repositories, grant domain.Grant, id domain.StorageID, need domain.ProjectRole,
) (domain.ProjectRole, error) {
	role, err := storageRole(ctx, repos, grant, id)
	if err != nil {
		return "", err
	}

	if !role.AtLeast(need) {
		return "", domain.ErrStorageRoleRequired
	}

	return role, nil
}

// storageRoles returns what grant may do in each known storage among ids,
// domain.ProjectRoleNone where it reaches nothing. Unknown storages are
// left out.
func storageRoles(
	ctx context.Context, repos Repositories, grant domain.Grant, ids []domain.StorageID,
) (map[domain.StorageID]domain.ProjectRole, error) {
	paths, err := repos.Storages.Paths(ctx, unique(ids))
	if err != nil {
		return nil, fmt.Errorf("get storage paths: %w", err)
	}

	roles := make(map[domain.StorageID]domain.ProjectRole, len(paths))
	for id, path := range paths {
		roles[id] = grant.StorageRoleIn(path)
	}

	return roles, nil
}

// higherRole returns the role of a and b that allows more.
func higherRole(a, b domain.ProjectRole) domain.ProjectRole {
	if b.AtLeast(a) {
		return b
	}

	return a
}

func storageEvent(actor domain.UserID, action domain.AuditAction, st domain.Storage, changes domain.AuditChanges) auditEvent {
	return auditEvent{
		actor: &actor, action: action, changes: changes,
		targetType: domain.AuditTargetStorage, targetID: st.ID.String(), targetLabel: st.Name,
	}
}
