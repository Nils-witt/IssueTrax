package domain

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// Scope names one kind of access a service account may be granted.
type Scope string

// Scopes. A ":write" scope implies the ":read" scope of the same area, and
// comments:write and attachments:write imply issues:read.
//
// The project-bound scopes (projects, issues, comments, attachments) only
// reach the projects a grant allows, the storage scopes only the storages it
// allows; the others are global.
const (
	ScopeProjectsRead     Scope = "projects:read"
	ScopeProjectsWrite    Scope = "projects:write"
	ScopeIssuesRead       Scope = "issues:read"
	ScopeIssuesWrite      Scope = "issues:write"
	ScopeCommentsWrite    Scope = "comments:write"
	ScopeAttachmentsWrite Scope = "attachments:write"
	ScopeStorageRead      Scope = "storage:read"
	ScopeStorageWrite     Scope = "storage:write"
	ScopeCatalogRead      Scope = "catalog:read"
	ScopeCatalogWrite     Scope = "catalog:write"
	ScopeUsersRead        Scope = "users:read"
)

// AllScopes lists every scope in display order.
var AllScopes = []Scope{
	ScopeProjectsRead, ScopeProjectsWrite, ScopeIssuesRead, ScopeIssuesWrite, ScopeCommentsWrite,
	ScopeAttachmentsWrite, ScopeStorageRead, ScopeStorageWrite, ScopeCatalogRead, ScopeCatalogWrite, ScopeUsersRead,
}

// Valid reports whether s is a known scope.
func (s Scope) Valid() bool { return slices.Contains(AllScopes, s) }

// impliedScopes maps a scope to the one it grants in addition to itself.
var impliedScopes = map[Scope]Scope{
	ScopeProjectsWrite:    ScopeProjectsRead,
	ScopeIssuesWrite:      ScopeIssuesRead,
	ScopeCommentsWrite:    ScopeIssuesRead,
	ScopeAttachmentsWrite: ScopeIssuesRead,
	ScopeStorageWrite:     ScopeStorageRead,
	ScopeCatalogWrite:     ScopeCatalogRead,
}

// Grant is what a service account, or one of its API keys, may do: a set
// of scopes, the projects the project-bound scopes reach and the storages
// (with their subtrees) the storage scopes reach.
//
// The zero value grants nothing. People signed in through the identity
// provider are not limited by grants (see FullGrant).
type Grant struct {
	// AllScopes grants every scope, including ones added in later versions.
	AllScopes bool
	// Scopes are the granted scopes when AllScopes is false: sorted,
	// unique, with implied scopes included.
	Scopes []Scope
	// AllProjects lets project-bound scopes reach every project, including
	// ones created later.
	AllProjects bool
	// Projects are the reachable projects when AllProjects is false: sorted
	// and unique.
	Projects []ProjectKey
	// ProjectRoles, when not nil, further limits the project-bound scopes
	// per project: what a person may do in each project they reach. It is
	// set only by PersonGrant; service account grants never have it.
	ProjectRoles map[ProjectKey]ProjectRole
	// AllStorages lets the storage scopes reach every storage, including
	// ones created later.
	AllStorages bool
	// Storages are the storages whose subtrees the storage scopes reach
	// when AllStorages is false: sorted and unique.
	Storages []StorageID
	// StorageRoles, when not nil, replaces Storages for people: the roles
	// given to the person directly per storage (by default role or
	// membership), inherited down the tree (see StorageRoleAlong). It is
	// set only by PersonGrant.
	StorageRoles map[StorageID]ProjectRole
}

// FullGrant returns a grant that allows everything.
func FullGrant() Grant { return Grant{AllScopes: true, AllProjects: true, AllStorages: true} }

// PersonGrant returns what a person with the given effective project roles
// and direct storage roles may do: every global scope, in each project what
// their role there allows and in each storage what the highest role on it
// or its ancestors allows. Projects and storages with ProjectRoleNone (or
// missing) are not reachable. Administrators get FullGrant instead.
func PersonGrant(projectRoles map[ProjectKey]ProjectRole, storageRoles map[StorageID]ProjectRole) Grant {
	g := Grant{
		AllScopes:    true,
		Projects:     []ProjectKey{},
		ProjectRoles: make(map[ProjectKey]ProjectRole, len(projectRoles)),
		Storages:     []StorageID{},
		StorageRoles: make(map[StorageID]ProjectRole, len(storageRoles)),
	}

	for key, role := range projectRoles {
		if role.ValidMemberRole() {
			g.Projects = append(g.Projects, key)
			g.ProjectRoles[key] = role
		}
	}

	for id, role := range storageRoles {
		if role.ValidMemberRole() {
			g.Storages = append(g.Storages, id)
			g.StorageRoles[id] = role
		}
	}

	slices.Sort(g.Projects)
	g.Storages = sortedStorageIDs(g.Storages)

	return g
}

// GrantParams are the raw inputs of NewGrant. Scopes is ignored when
// AllScopes is set, Projects when AllProjects is set and Storages (storage
// IDs) when AllStorages is set.
type GrantParams struct {
	AllScopes   bool
	Scopes      []string
	AllProjects bool
	Projects    []string
	AllStorages bool
	Storages    []string
}

// NewGrant validates and normalizes a grant. Invalid entries are reported
// as "scopes.<i>", "projects.<i>" and "storages.<i>" (FieldInvalid).
func NewGrant(p GrantParams) (Grant, error) {
	f := fieldErrors{}
	g := Grant{AllScopes: p.AllScopes, AllProjects: p.AllProjects, AllStorages: p.AllStorages}

	if !p.AllScopes {
		set := make([]Scope, 0, len(p.Scopes))

		for i, s := range p.Scopes {
			sc := Scope(strings.ToLower(strings.TrimSpace(s)))
			if !sc.Valid() {
				f.add("scopes."+strconv.Itoa(i), FieldInvalid)
				continue
			}

			set = append(set, sc)
			if imp, ok := impliedScopes[sc]; ok {
				set = append(set, imp)
			}
		}

		g.Scopes = sortedUnique(set)
	}

	if !p.AllProjects {
		keys := make([]ProjectKey, 0, len(p.Projects))

		for i, p := range p.Projects {
			k := NormalizeProjectKey(p)
			if !k.Valid() {
				f.add("projects."+strconv.Itoa(i), FieldInvalid)
				continue
			}

			keys = append(keys, k)
		}

		g.Projects = sortedUnique(keys)
	}

	if !p.AllStorages {
		ids := make([]StorageID, 0, len(p.Storages))

		for i, raw := range p.Storages {
			id, err := uuid.Parse(strings.TrimSpace(raw))
			if err != nil {
				f.add("storages."+strconv.Itoa(i), FieldInvalid)
				continue
			}

			ids = append(ids, StorageID(id))
		}

		g.Storages = sortedStorageIDs(ids)
	}

	if err := f.err(); err != nil {
		return Grant{}, err
	}

	return g, nil
}

// Allows reports whether g includes scope s.
func (g Grant) Allows(s Scope) bool {
	return g.AllScopes || slices.Contains(g.Scopes, s)
}

// AllowsProject reports whether project-bound scopes of g reach project.
func (g Grant) AllowsProject(project ProjectKey) bool {
	return g.AllProjects || slices.Contains(g.Projects, project)
}

// Allowed reports whether g includes scope s for project, taking a
// person's role in the project into account. An empty project checks the
// scope alone.
func (g Grant) Allowed(s Scope, project ProjectKey) bool {
	return g.Allows(s) && (project == "" || g.AllowsProject(project) && g.RoleAllows(s, project))
}

// RoleAllows reports whether a person's role in project permits scope s.
// Grants without project roles (service accounts, admins) always pass, as
// does every scope that is not bound to a project.
func (g Grant) RoleAllows(s Scope, project ProjectKey) bool {
	return g.ProjectRoles == nil || g.ProjectRoles[project].Permits(s)
}

// RoleIn returns what g may do in project, expressed as a role. For grants
// without project roles it is derived from the scopes: projects:write is
// maintainer, issues:write editor, a read scope viewer.
func (g Grant) RoleIn(project ProjectKey) ProjectRole {
	if g.ProjectRoles != nil {
		return EffectiveProjectRole(ProjectRoleNone, g.ProjectRoles[project])
	}

	switch {
	case !g.AllowsProject(project):
		return ProjectRoleNone
	case g.Allows(ScopeProjectsWrite):
		return ProjectRoleMaintainer
	case g.Allows(ScopeIssuesWrite):
		return ProjectRoleEditor
	case g.Allows(ScopeIssuesRead), g.Allows(ScopeProjectsRead):
		return ProjectRoleViewer
	default:
		return ProjectRoleNone
	}
}

// AllowsStorage reports whether the storage scopes of g reach the last
// storage of path (its ancestors from the root down, then itself).
func (g Grant) AllowsStorage(path []StorageID) bool {
	return g.StorageAccess().Reaches(path)
}

// StorageRoleIn returns what g may do in the last storage of path (its
// ancestors from the root down, then itself), expressed as a role. For
// people it is the highest of their storage roles along path; for other
// grants it is derived from the scopes where the storage is reachable:
// storage:write is maintainer, storage:read viewer.
func (g Grant) StorageRoleIn(path []StorageID) ProjectRole {
	switch {
	case g.StorageRoles != nil:
		return StorageRoleAlong(g.StorageRoles, path)
	case !g.AllowsStorage(path):
		return ProjectRoleNone
	case g.Allows(ScopeStorageWrite):
		return ProjectRoleMaintainer
	case g.Allows(ScopeStorageRead):
		return ProjectRoleViewer
	default:
		return ProjectRoleNone
	}
}

// StorageAccess returns the storages g reaches.
func (g Grant) StorageAccess() StorageAccess {
	if g.AllStorages {
		return AllStorageAccess()
	}

	return StorageAccess{roots: slices.Clone(g.Storages)}
}

// MayCreateRootStorages reports whether g may create storages without a
// parent (given storage:write): people may, as may keys that reach every
// storage; keys limited to some storages may not add more.
func (g Grant) MayCreateRootStorages() bool {
	return g.Allows(ScopeStorageWrite) && (g.AllStorages || g.StorageRoles != nil)
}

// MayCreateProjects reports whether g may create projects (given
// projects:write): people may, as may keys that reach every project; keys
// limited to some projects may not add more.
func (g Grant) MayCreateProjects() bool {
	return g.Allows(ScopeProjectsWrite) && (g.AllProjects || g.ProjectRoles != nil)
}

// ProjectAccess returns the projects g reaches.
func (g Grant) ProjectAccess() ProjectAccess {
	if g.AllProjects {
		return AllProjectAccess()
	}

	return ProjectAccess{keys: slices.Clone(g.Projects)}
}

// Intersect returns what both g and o allow: an API key may do no more
// than its service account.
func (g Grant) Intersect(o Grant) Grant {
	return Grant{
		AllScopes:   g.AllScopes && o.AllScopes,
		Scopes:      intersectLimits(g.AllScopes, g.Scopes, o.AllScopes, o.Scopes, cmp.Compare[Scope]),
		AllProjects: g.AllProjects && o.AllProjects,
		Projects:    intersectLimits(g.AllProjects, g.Projects, o.AllProjects, o.Projects, cmp.Compare[ProjectKey]),
		AllStorages: g.AllStorages && o.AllStorages,
		Storages:    intersectLimits(g.AllStorages, g.Storages, o.AllStorages, o.Storages, compareStorageIDs),
	}
}

// CheckWithin returns a validation error unless the scopes and projects g
// lists explicitly lie within limit: an API key may not be granted more than
// its service account. AllScopes, AllProjects and AllStorages always pass,
// since on a key they mean "whatever the account is granted". The error
// marks "scopes", "projects" and/or "storages" with FieldOutOfRange.
func (g Grant) CheckWithin(limit Grant) error {
	f := fieldErrors{}

	if !g.AllScopes && slices.ContainsFunc(g.Scopes, func(s Scope) bool { return !limit.Allows(s) }) {
		f.add("scopes", FieldOutOfRange)
	}

	if !g.AllProjects && slices.ContainsFunc(g.Projects, func(p ProjectKey) bool { return !limit.AllowsProject(p) }) {
		f.add("projects", FieldOutOfRange)
	}

	if !g.AllStorages && !limit.AllStorages &&
		slices.ContainsFunc(g.Storages, func(id StorageID) bool { return !slices.Contains(limit.Storages, id) }) {
		f.add("storages", FieldOutOfRange)
	}

	return f.err()
}

// CheckGrantableBy returns a validation error unless a person who may do
// what actor allows (domain.FullGrant for admins, else their PersonGrant)
// may give a service account g: a service account must never reach more
// than the person granting it.
//
//   - Project-bound scopes need every listed project to allow each of them
//     to the actor (by role), and AllProjects needs the actor to reach every
//     project.
//   - Storage scopes make a service account maintainer (storage:write) or
//     viewer (storage:read) of the storages it reaches (see StorageRoleIn),
//     so the actor needs at least that role on every listed storage, and
//     AllStorages needs the actor to reach every storage. storagePaths maps
//     each listed storage to its path (ancestors from the root, then
//     itself); missing storages are out of range.
//
// Global scopes pass. The error marks "projects" and/or "storages" with
// FieldOutOfRange.
func (g Grant) CheckGrantableBy(actor Grant, storagePaths map[StorageID][]StorageID) error {
	f := fieldErrors{}

	var projectScopes []Scope

	storageNeed := ProjectRoleNone

	for _, s := range AllScopes {
		switch {
		case !g.Allows(s):
		case s.ProjectBound():
			projectScopes = append(projectScopes, s)
		case s == ScopeStorageWrite:
			storageNeed = ProjectRoleMaintainer
		case s == ScopeStorageRead && storageNeed == ProjectRoleNone:
			storageNeed = ProjectRoleViewer
		}
	}

	if len(projectScopes) > 0 && !projectsGrantable(g, actor, projectScopes) {
		f.add("projects", FieldOutOfRange)
	}

	if storageNeed != ProjectRoleNone && !storagesGrantable(g, actor, storageNeed, storagePaths) {
		f.add("storages", FieldOutOfRange)
	}

	return f.err()
}

// projectsGrantable reports whether actor may hand out scopes in every
// project g reaches.
func projectsGrantable(g, actor Grant, scopes []Scope) bool {
	if g.AllProjects {
		return actor.AllProjects && actor.ProjectRoles == nil
	}

	for _, p := range g.Projects {
		for _, s := range scopes {
			if !actor.Allowed(s, p) {
				return false
			}
		}
	}

	return true
}

// storagesGrantable reports whether actor has at least need in every
// storage g reaches.
func storagesGrantable(g, actor Grant, need ProjectRole, paths map[StorageID][]StorageID) bool {
	if g.AllStorages {
		return actor.AllStorages && actor.StorageRoles == nil
	}

	for _, id := range g.Storages {
		path, ok := paths[id]
		if !ok || !actor.StorageRoleIn(path).AtLeast(need) {
			return false
		}
	}

	return true
}

// Equal reports whether g and o grant the same.
func (g Grant) Equal(o Grant) bool {
	return g.AllScopes == o.AllScopes && g.AllProjects == o.AllProjects &&
		(g.AllScopes || slices.Equal(g.Scopes, o.Scopes)) &&
		(g.AllProjects || slices.Equal(g.Projects, o.Projects)) &&
		g.AllStorages == o.AllStorages && (g.AllStorages || slices.Equal(g.Storages, o.Storages))
}

// String describes g for the audit log, e.g. "issues:read issues:write @ TRAX
// OPS". Storages are added as " storages: <ids>" unless g reaches every
// storage.
func (g Grant) String() string {
	scopes := "*"

	if !g.AllScopes {
		parts := make([]string, 0, len(g.Scopes))
		for _, s := range g.Scopes {
			parts = append(parts, string(s))
		}

		scopes = strings.Join(parts, " ")
		if scopes == "" {
			scopes = "-"
		}
	}

	projects := "*"

	if !g.AllProjects {
		parts := make([]string, 0, len(g.Projects))
		for _, p := range g.Projects {
			parts = append(parts, string(p))
		}

		projects = strings.Join(parts, " ")
		if projects == "" {
			projects = "-"
		}
	}

	desc := scopes + " @ " + projects

	if !g.AllStorages {
		parts := make([]string, 0, len(g.Storages))
		for _, id := range g.Storages {
			parts = append(parts, id.String())
		}

		storages := strings.Join(parts, " ")
		if storages == "" {
			storages = "-"
		}

		desc += " storages: " + storages
	}

	return desc
}

// ProjectAccess is the set of projects a caller may see. The zero value
// reaches no project.
type ProjectAccess struct {
	all  bool
	keys []ProjectKey
}

// AllProjectAccess reaches every project.
func AllProjectAccess() ProjectAccess { return ProjectAccess{all: true} }

// ProjectAccessTo reaches only keys.
func ProjectAccessTo(keys ...ProjectKey) ProjectAccess {
	return ProjectAccess{keys: sortedUnique(slices.Clone(keys))}
}

// All reports whether a reaches every project.
func (a ProjectAccess) All() bool { return a.all }

// Keys returns the reachable projects when All is false.
func (a ProjectAccess) Keys() []ProjectKey { return slices.Clone(a.keys) }

// Allows reports whether a reaches project.
func (a ProjectAccess) Allows(project ProjectKey) bool {
	return a.all || slices.Contains(a.keys, project)
}

func sortedUnique[T ~string](s []T) []T {
	slices.Sort(s)

	return slices.Compact(s)
}

// intersectLimits returns the entries both a and b allow, where an "all"
// flag allows everything and otherwise the sorted list does: nil when both
// allow everything, else a list (empty rather than nil).
func intersectLimits[T any](allA bool, a []T, allB bool, b []T, compare func(T, T) int) []T {
	switch {
	case allA && allB:
		return nil
	case allA:
		return append([]T{}, b...)
	case allB:
		return append([]T{}, a...)
	}

	r := []T{}

	for _, v := range a {
		if _, ok := slices.BinarySearchFunc(b, v, compare); ok {
			r = append(r, v)
		}
	}

	return r
}

// AllowsChange reports whether g may hear about c: it needs the read scope
// of what changed and, for project changes, access to the project.
func (g Grant) AllowsChange(c Change) bool {
	var scope Scope

	switch c.Kind {
	case ChangeProject:
		scope = ScopeProjectsRead
	case ChangeTags, ChangeIssue, ChangeComments, ChangeAttachments:
		scope = ScopeIssuesRead
	case ChangeStorages, ChangeStorageItems:
		scope = ScopeStorageRead
	case ChangeItemTypes, ChangeManufacturers:
		scope = ScopeCatalogRead
	default:
		return g.AllScopes && g.AllProjects
	}

	return g.Allowed(scope, c.Project)
}
