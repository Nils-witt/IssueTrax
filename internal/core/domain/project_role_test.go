package domain_test

import (
	"slices"
	"testing"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

func TestEffectiveProjectRole(t *testing.T) {
	t.Parallel()

	tests := []struct {
		def, member, want domain.ProjectRole
	}{
		{domain.ProjectRoleEditor, "", domain.ProjectRoleEditor},
		{domain.ProjectRoleNone, "", domain.ProjectRoleNone},
		{"", "", domain.ProjectRoleNone},
		{domain.ProjectRoleNone, domain.ProjectRoleViewer, domain.ProjectRoleViewer},
		{domain.ProjectRoleEditor, domain.ProjectRoleViewer, domain.ProjectRoleEditor},
		{domain.ProjectRoleViewer, domain.ProjectRoleMaintainer, domain.ProjectRoleMaintainer},
	}
	for _, tt := range tests {
		if got := domain.EffectiveProjectRole(tt.def, tt.member); got != tt.want {
			t.Errorf("EffectiveProjectRole(%q, %q) = %q, want %q", tt.def, tt.member, got, tt.want)
		}
	}
}

func TestProjectRole_Permits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		role  domain.ProjectRole
		scope domain.Scope
		want  bool
	}{
		{domain.ProjectRoleNone, domain.ScopeIssuesRead, false},
		{domain.ProjectRoleViewer, domain.ScopeIssuesRead, true},
		{domain.ProjectRoleViewer, domain.ScopeProjectsRead, true},
		{domain.ProjectRoleViewer, domain.ScopeCommentsWrite, false},
		{domain.ProjectRoleEditor, domain.ScopeIssuesWrite, true},
		{domain.ProjectRoleEditor, domain.ScopeAttachmentsWrite, true},
		{domain.ProjectRoleEditor, domain.ScopeProjectsWrite, false},
		{domain.ProjectRoleMaintainer, domain.ScopeProjectsWrite, true},
		// Global scopes are not limited by roles.
		{domain.ProjectRoleNone, domain.ScopeStorageWrite, true},
	}
	for _, tt := range tests {
		if got := tt.role.Permits(tt.scope); got != tt.want {
			t.Errorf("%q.Permits(%q) = %v, want %v", tt.role, tt.scope, got, tt.want)
		}
	}
}

func TestPersonGrant(t *testing.T) {
	t.Parallel()

	g := domain.PersonGrant(map[domain.ProjectKey]domain.ProjectRole{
		"TRAX": domain.ProjectRoleViewer, "OPS": domain.ProjectRoleMaintainer, "GONE": domain.ProjectRoleNone,
	}, nil)

	if want := []domain.ProjectKey{"OPS", "TRAX"}; !slices.Equal(g.Projects, want) || g.AllProjects {
		t.Fatalf("Projects = %v (all %v), want %v", g.Projects, g.AllProjects, want)
	}

	tests := []struct {
		scope   domain.Scope
		project domain.ProjectKey
		want    bool
	}{
		{domain.ScopeIssuesRead, "TRAX", true},
		{domain.ScopeIssuesWrite, "TRAX", false},
		{domain.ScopeProjectsWrite, "OPS", true},
		{domain.ScopeIssuesRead, "GONE", false},
		{domain.ScopeIssuesRead, "NEW", false},
		{domain.ScopeCatalogWrite, "", true},
	}
	for _, tt := range tests {
		if got := g.Allowed(tt.scope, tt.project); got != tt.want {
			t.Errorf("Allowed(%q, %q) = %v, want %v", tt.scope, tt.project, got, tt.want)
		}
	}

	if g.RoleIn("TRAX") != domain.ProjectRoleViewer || g.RoleIn("NEW") != domain.ProjectRoleNone {
		t.Errorf("RoleIn() = %q, %q", g.RoleIn("TRAX"), g.RoleIn("NEW"))
	}

	if !g.MayCreateProjects() {
		t.Error("people may not create projects")
	}

	if !g.AllowsChange(domain.Change{Kind: domain.ChangeIssue, Project: "TRAX"}) ||
		g.AllowsChange(domain.Change{Kind: domain.ChangeIssue, Project: "NEW"}) {
		t.Error("AllowsChange() does not follow the project roles")
	}
}

func TestGrant_RoleInAndMayCreateProjects(t *testing.T) {
	t.Parallel()

	if r := domain.FullGrant().RoleIn("ANY"); r != domain.ProjectRoleMaintainer {
		t.Errorf("FullGrant().RoleIn() = %q, want maintainer", r)
	}

	limited := grant(t, false, []string{"issues:write", "projects:write"}, false, []string{"TRAX"})
	if limited.MayCreateProjects() {
		t.Error("a key limited to some projects may create projects")
	}

	if r := limited.RoleIn("OPS"); r != domain.ProjectRoleNone {
		t.Errorf("RoleIn(unreached) = %q, want none", r)
	}

	if r := grant(t, false, []string{"issues:read"}, true, nil).RoleIn("TRAX"); r != domain.ProjectRoleViewer {
		t.Errorf("RoleIn(read-only key) = %q, want viewer", r)
	}
}

func TestNewProject_DefaultRole(t *testing.T) {
	t.Parallel()

	p, err := domain.NewProject(domain.NewProjectParams{Key: "TRAX", Name: "IssueTrax"})
	if err != nil || p.DefaultRole != domain.DefaultProjectRole {
		t.Fatalf("NewProject() = %+v, %v; want default role %q", p, err, domain.DefaultProjectRole)
	}

	p, err = domain.NewProject(domain.NewProjectParams{Key: "TRAX", Name: "IssueTrax", DefaultRole: " Viewer "})
	if err != nil || p.DefaultRole != domain.ProjectRoleViewer {
		t.Fatalf("NewProject(viewer) = %+v, %v", p, err)
	}

	_, err = domain.NewProject(domain.NewProjectParams{Key: "TRAX", Name: "IssueTrax", DefaultRole: "maintainer"})
	wantFields(t, err, map[string]string{"defaultRole": domain.FieldInvalid})

	bad := "owner"
	err = p.Apply(domain.ProjectChanges{DefaultRole: &bad}, p.CreatedAt)
	wantFields(t, err, map[string]string{"defaultRole": domain.FieldInvalid})
}

func TestNewProjectMember(t *testing.T) {
	t.Parallel()

	if _, err := domain.NewProjectMember(domain.ProjectID{}, domain.UserID{}, "none", testNow); err == nil {
		t.Error("NewProjectMember(none) succeeded")
	}

	m, err := domain.NewProjectMember(domain.ProjectID{}, domain.UserID{}, "Editor", testNow)
	if err != nil || m.Role != domain.ProjectRoleEditor {
		t.Fatalf("NewProjectMember(Editor) = %+v, %v", m, err)
	}
}
