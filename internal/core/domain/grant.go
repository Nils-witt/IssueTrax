package domain

import (
	"slices"
	"strconv"
	"strings"
)

// Scope names one kind of access a service account may be granted.
type Scope string

// Scopes. A ":write" scope implies the ":read" scope of the same area, and
// comments:write and attachments:write imply issues:read.
//
// The project-bound scopes (projects, issues, comments, attachments) only
// reach the projects a grant allows; the others are global.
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
// of scopes and the projects the project-bound scopes reach.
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
}

// FullGrant returns a grant that allows everything.
func FullGrant() Grant { return Grant{AllScopes: true, AllProjects: true} }

// PersonGrant returns what a person with the given effective project roles
// may do: every global scope, and in each project what their role there
// allows. Projects with ProjectRoleNone (or missing) are not reachable.
// Administrators get FullGrant instead.
func PersonGrant(roles map[ProjectKey]ProjectRole) Grant {
	g := Grant{AllScopes: true, Projects: []ProjectKey{}, ProjectRoles: make(map[ProjectKey]ProjectRole, len(roles))}

	for key, role := range roles {
		if role.ValidMemberRole() {
			g.Projects = append(g.Projects, key)
			g.ProjectRoles[key] = role
		}
	}

	slices.Sort(g.Projects)

	return g
}

// NewGrant validates and normalizes a grant. scopes is ignored when
// allScopes is set and projects when allProjects is set. Invalid entries are
// reported as "scopes.<i>" and "projects.<i>" (FieldInvalid).
func NewGrant(allScopes bool, scopes []string, allProjects bool, projects []string) (Grant, error) {
	f := fieldErrors{}
	g := Grant{AllScopes: allScopes, AllProjects: allProjects}

	if !allScopes {
		set := make([]Scope, 0, len(scopes))

		for i, s := range scopes {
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

	if !allProjects {
		keys := make([]ProjectKey, 0, len(projects))

		for i, p := range projects {
			k := NormalizeProjectKey(p)
			if !k.Valid() {
				f.add("projects."+strconv.Itoa(i), FieldInvalid)
				continue
			}

			keys = append(keys, k)
		}

		g.Projects = sortedUnique(keys)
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
	r := Grant{AllScopes: g.AllScopes && o.AllScopes, AllProjects: g.AllProjects && o.AllProjects}

	switch {
	case r.AllScopes:
	case g.AllScopes:
		r.Scopes = slices.Clone(o.Scopes)
	case o.AllScopes:
		r.Scopes = slices.Clone(g.Scopes)
	default:
		r.Scopes = intersectSorted(g.Scopes, o.Scopes)
	}

	switch {
	case r.AllProjects:
	case g.AllProjects:
		r.Projects = slices.Clone(o.Projects)
	case o.AllProjects:
		r.Projects = slices.Clone(g.Projects)
	default:
		r.Projects = intersectSorted(g.Projects, o.Projects)
	}

	if r.Scopes == nil && !r.AllScopes {
		r.Scopes = []Scope{}
	}

	if r.Projects == nil && !r.AllProjects {
		r.Projects = []ProjectKey{}
	}

	return r
}

// CheckWithin returns a validation error unless the scopes and projects g
// lists explicitly lie within limit: an API key may not be granted more than
// its service account. AllScopes and AllProjects always pass, since on a key
// they mean "whatever the account is granted". The error marks "scopes"
// and/or "projects" with FieldOutOfRange.
func (g Grant) CheckWithin(limit Grant) error {
	f := fieldErrors{}

	if !g.AllScopes && slices.ContainsFunc(g.Scopes, func(s Scope) bool { return !limit.Allows(s) }) {
		f.add("scopes", FieldOutOfRange)
	}

	if !g.AllProjects && slices.ContainsFunc(g.Projects, func(p ProjectKey) bool { return !limit.AllowsProject(p) }) {
		f.add("projects", FieldOutOfRange)
	}

	return f.err()
}

// Equal reports whether g and o grant the same.
func (g Grant) Equal(o Grant) bool {
	return g.AllScopes == o.AllScopes && g.AllProjects == o.AllProjects &&
		(g.AllScopes || slices.Equal(g.Scopes, o.Scopes)) &&
		(g.AllProjects || slices.Equal(g.Projects, o.Projects))
}

// String describes g for the audit log, e.g. "issues:read issues:write @ TRAX OPS".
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

	return scopes + " @ " + projects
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

// intersectSorted returns the elements of the sorted lists a and b that are
// in both.
func intersectSorted[T ~string](a, b []T) []T {
	r := []T{}

	for _, v := range a {
		if _, ok := slices.BinarySearch(b, v); ok {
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
