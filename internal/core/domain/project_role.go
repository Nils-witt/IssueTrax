package domain

import (
	"slices"
	"strings"
	"time"
)

// ProjectRole is what a person may do in one project. Roles are ordered:
// each includes everything the roles before it allow.
type ProjectRole string

// Project roles.
const (
	// ProjectRoleNone reaches nothing: the project is invisible.
	ProjectRoleNone ProjectRole = "none"
	// ProjectRoleViewer reads the project, its issues, comments and
	// attachments.
	ProjectRoleViewer ProjectRole = "viewer"
	// ProjectRoleEditor also creates and changes issues, comments and
	// attachments.
	ProjectRoleEditor ProjectRole = "editor"
	// ProjectRoleMaintainer also changes the project's settings, tags and
	// who may do what in it.
	ProjectRoleMaintainer ProjectRole = "maintainer"
)

// ProjectRoles lists the roles from least to most access.
var ProjectRoles = []ProjectRole{ProjectRoleNone, ProjectRoleViewer, ProjectRoleEditor, ProjectRoleMaintainer}

// DefaultProjectRole is the default role of new projects: every signed-in
// person may work on them until a maintainer restricts them.
const DefaultProjectRole = ProjectRoleEditor

// rank orders roles; unknown roles rank like ProjectRoleNone.
func (r ProjectRole) rank() int { return max(slices.Index(ProjectRoles, r), 0) }

// AtLeast reports whether r allows everything o allows.
func (r ProjectRole) AtLeast(o ProjectRole) bool { return r.rank() >= o.rank() }

// ValidMemberRole reports whether r can be given to a project member.
func (r ProjectRole) ValidMemberRole() bool { return r.rank() > 0 }

// ValidDefaultRole reports whether r can be a project's default role, the
// role of every signed-in person who is not a member. Maintainer is not
// allowed, so only chosen people manage who may do what.
func (r ProjectRole) ValidDefaultRole() bool {
	return r == ProjectRoleNone || r == ProjectRoleViewer || r == ProjectRoleEditor
}

// ParseProjectRole normalizes s; use the Valid* methods to check the result.
func ParseProjectRole(s string) ProjectRole {
	return ProjectRole(strings.ToLower(strings.TrimSpace(s)))
}

// EffectiveProjectRole is what a person may do in a project: the higher of
// the project's default role and their membership role (ProjectRoleNone or
// "" without membership).
func EffectiveProjectRole(defaultRole, memberRole ProjectRole) ProjectRole {
	if memberRole.rank() > defaultRole.rank() {
		return memberRole
	}

	if defaultRole.rank() == 0 {
		return ProjectRoleNone
	}

	return defaultRole
}

// roleScopes is the least role each project-bound scope needs.
var roleScopes = map[Scope]ProjectRole{
	ScopeProjectsRead:     ProjectRoleViewer,
	ScopeIssuesRead:       ProjectRoleViewer,
	ScopeIssuesWrite:      ProjectRoleEditor,
	ScopeCommentsWrite:    ProjectRoleEditor,
	ScopeAttachmentsWrite: ProjectRoleEditor,
	ScopeProjectsWrite:    ProjectRoleMaintainer,
}

// ProjectBound reports whether s acts on single projects (and so is limited
// by a grant's projects and a person's project roles).
func (s Scope) ProjectBound() bool {
	_, ok := roleScopes[s]

	return ok
}

// Permits reports whether r includes scope s. Scopes that are not bound to
// a project are not limited by roles.
func (r ProjectRole) Permits(s Scope) bool {
	need, ok := roleScopes[s]

	return !ok || r.AtLeast(need)
}

// ProjectMember gives a person a role in a project beyond its default role.
type ProjectMember struct {
	Project   ProjectID
	User      UserID
	Role      ProjectRole
	CreatedAt time.Time
}

// NewProjectMember validates role and builds a membership.
func NewProjectMember(project ProjectID, user UserID, role string, now time.Time) (ProjectMember, error) {
	r := ParseProjectRole(role)
	if !r.ValidMemberRole() {
		return ProjectMember{}, NewValidationError(map[string]string{"role": FieldInvalid})
	}

	return ProjectMember{Project: project, User: user, Role: r, CreatedAt: now}, nil
}
