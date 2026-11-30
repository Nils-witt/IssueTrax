package domain

import (
	"bytes"
	"slices"
	"time"
)

// Storages reuse the project roles (ProjectRole). In a storage:
//
//   - ProjectRoleViewer sees the storage, its subtree and the items kept there;
//   - ProjectRoleEditor also creates child storages and creates, changes,
//     moves and deletes items;
//   - ProjectRoleMaintainer also renames and moves the storage and changes
//     its default role and members.
//
// Roles are inherited down the tree: a person's role in a storage is the
// highest role given to them (by default role or membership) on it or any
// of its ancestors, so a child storage can widen access but never narrow it.

// StorageMember gives a person a role in a storage and its subtree beyond
// the default roles.
type StorageMember struct {
	Storage   StorageID
	User      UserID
	Role      ProjectRole
	CreatedAt time.Time
}

// NewStorageMember validates role and builds a membership.
func NewStorageMember(storage StorageID, user UserID, role string, now time.Time) (StorageMember, error) {
	r := ParseProjectRole(role)
	if !r.ValidMemberRole() {
		return StorageMember{}, NewValidationError(map[string]string{"role": FieldInvalid})
	}

	return StorageMember{Storage: storage, User: user, Role: r, CreatedAt: now}, nil
}

// StorageRoleAlong returns the role a person has in the last storage of
// path (its ancestors from the root down, then itself), given the roles
// assigned to them directly per storage: the highest along the path.
func StorageRoleAlong(roles map[StorageID]ProjectRole, path []StorageID) ProjectRole {
	best := ProjectRoleNone

	for _, id := range path {
		if r := roles[id]; r.rank() > best.rank() {
			best = r
		}
	}

	return best
}

// storageRoleScopes is the least storage role each storage scope needs.
var storageRoleScopes = map[Scope]ProjectRole{
	ScopeStorageRead:  ProjectRoleViewer,
	ScopeStorageWrite: ProjectRoleEditor,
}

// StorageBound reports whether s acts on storages (and so is limited by a
// grant's storages and a person's storage roles).
func (s Scope) StorageBound() bool {
	_, ok := storageRoleScopes[s]

	return ok
}

// StorageAccess is the set of storages a caller may see: every storage, or
// the subtrees of some storages. The zero value reaches no storage.
type StorageAccess struct {
	all   bool
	roots []StorageID
}

// AllStorageAccess reaches every storage.
func AllStorageAccess() StorageAccess { return StorageAccess{all: true} }

// StorageAccessTo reaches the subtrees of roots.
func StorageAccessTo(roots ...StorageID) StorageAccess {
	return StorageAccess{roots: sortedStorageIDs(slices.Clone(roots))}
}

// All reports whether a reaches every storage.
func (a StorageAccess) All() bool { return a.all }

// Roots returns the storages whose subtrees a reaches when All is false.
func (a StorageAccess) Roots() []StorageID { return slices.Clone(a.roots) }

// Reaches reports whether a reaches the last storage of path (its
// ancestors from the root down, then itself).
func (a StorageAccess) Reaches(path []StorageID) bool {
	return a.all || slices.ContainsFunc(path, func(id StorageID) bool { return slices.Contains(a.roots, id) })
}

// sortedStorageIDs sorts ids by their bytes (as Postgres orders uuids) and
// drops duplicates.
func sortedStorageIDs(ids []StorageID) []StorageID {
	slices.SortFunc(ids, compareStorageIDs)

	return slices.Compact(ids)
}

func compareStorageIDs(a, b StorageID) int { return bytes.Compare(a[:], b[:]) }
