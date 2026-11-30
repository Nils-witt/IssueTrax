package domain_test

import (
	"slices"
	"testing"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

func grant(t *testing.T, allScopes bool, scopes []string, allProjects bool, projects []string) domain.Grant {
	t.Helper()

	g, err := domain.NewGrant(domain.GrantParams{
		AllScopes: allScopes, Scopes: scopes, AllProjects: allProjects, Projects: projects, AllStorages: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	return g
}

func TestNewGrant(t *testing.T) {
	t.Parallel()

	g := grant(t, false, []string{" Issues:Write ", "storage:read", "comments:write", "issues:write"}, false, []string{"ops", " TRAX", "OPS"})

	wantScopes := []domain.Scope{
		domain.ScopeCommentsWrite, domain.ScopeIssuesRead, domain.ScopeIssuesWrite, domain.ScopeStorageRead,
	}
	if !slices.Equal(g.Scopes, wantScopes) {
		t.Errorf("Scopes = %v, want %v (normalized, implied reads added)", g.Scopes, wantScopes)
	}

	if want := []domain.ProjectKey{"OPS", "TRAX"}; !slices.Equal(g.Projects, want) {
		t.Errorf("Projects = %v, want %v", g.Projects, want)
	}

	all := grant(t, true, []string{"bogus"}, true, []string{"?"})
	if !all.Equal(domain.FullGrant()) {
		t.Errorf("NewGrant(all, all) = %+v, want full grant (lists ignored)", all)
	}

	_, err := domain.NewGrant(domain.GrantParams{
		Scopes: []string{"issues:read", "issues:delete"}, Projects: []string{"TRAX", "no key"},
		Storages: []string{"0190f5b4-0000-7000-8000-000000000001", "shelf"},
	})
	wantFields(t, err, map[string]string{
		"scopes.1": domain.FieldInvalid, "projects.1": domain.FieldInvalid, "storages.1": domain.FieldInvalid,
	})
}

func TestGrant_Allowed(t *testing.T) {
	t.Parallel()

	g := grant(t, false, []string{"issues:read", "catalog:read"}, false, []string{"TRAX"})

	tests := []struct {
		scope   domain.Scope
		project domain.ProjectKey
		want    bool
	}{
		{domain.ScopeIssuesRead, "TRAX", true},
		{domain.ScopeIssuesRead, "OPS", false},
		{domain.ScopeIssuesWrite, "TRAX", false},
		{domain.ScopeCatalogRead, "", true},
		{domain.ScopeStorageRead, "", false},
	}

	for _, tt := range tests {
		if got := g.Allowed(tt.scope, tt.project); got != tt.want {
			t.Errorf("Allowed(%s, %q) = %v, want %v", tt.scope, tt.project, got, tt.want)
		}
	}

	if (domain.Grant{}).Allows(domain.ScopeUsersRead) || (domain.Grant{}).AllowsProject("TRAX") {
		t.Error("the zero Grant allows something")
	}

	if !domain.FullGrant().Allowed(domain.ScopeCatalogWrite, "ANY") {
		t.Error("FullGrant() does not allow everything")
	}
}

func TestGrant_Intersect(t *testing.T) {
	t.Parallel()

	account := grant(t, false, []string{"issues:write", "storage:read"}, true, nil)

	tests := []struct {
		name string
		key  domain.Grant
		want domain.Grant
	}{
		{name: "inheriting key", key: domain.FullGrant(), want: account},
		{
			name: "narrower key",
			key:  grant(t, false, []string{"issues:read", "catalog:read"}, false, []string{"TRAX"}),
			want: grant(t, false, []string{"issues:read"}, false, []string{"TRAX"}),
		},
		{name: "nothing", key: domain.Grant{}, want: domain.Grant{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := account.Intersect(tt.key); !got.Equal(tt.want) {
				t.Errorf("Intersect() = %+v, want %+v", got, tt.want)
			}

			if got := tt.key.Intersect(account); !got.Equal(tt.want) {
				t.Errorf("Intersect() reversed = %+v, want %+v", got, tt.want)
			}
		})
	}

	projects := grant(t, true, nil, false, []string{"OPS", "TRAX"}).Intersect(grant(t, true, nil, false, []string{"TRAX", "WEB"}))
	if !slices.Equal(projects.Projects, []domain.ProjectKey{"TRAX"}) || !projects.AllScopes {
		t.Errorf("project intersection = %+v, want TRAX with all scopes", projects)
	}
}

func TestGrant_CheckWithin(t *testing.T) {
	t.Parallel()

	account := grant(t, false, []string{"issues:write"}, false, []string{"TRAX"})

	if err := domain.FullGrant().CheckWithin(account); err != nil {
		t.Errorf("inheriting key: %v", err)
	}

	if err := grant(t, false, []string{"issues:read"}, false, []string{"TRAX"}).CheckWithin(account); err != nil {
		t.Errorf("narrower key: %v", err)
	}

	err := grant(t, false, []string{"storage:read"}, false, []string{"OPS"}).CheckWithin(account)
	wantFields(t, err, map[string]string{"scopes": domain.FieldOutOfRange, "projects": domain.FieldOutOfRange})
}

func TestGrant_AllowsChange(t *testing.T) {
	t.Parallel()

	g := grant(t, false, []string{"issues:read", "storage:read"}, false, []string{"TRAX"})

	tests := []struct {
		change domain.Change
		want   bool
	}{
		{domain.Change{Kind: domain.ChangeIssue, Project: "TRAX", Issue: 1}, true},
		{domain.Change{Kind: domain.ChangeComments, Project: "OPS", Issue: 1}, false},
		{domain.Change{Kind: domain.ChangeProject, Project: "TRAX"}, false},
		{domain.Change{Kind: domain.ChangeStorageItems}, true},
		{domain.Change{Kind: domain.ChangeManufacturers}, false},
	}

	for _, tt := range tests {
		if got := g.AllowsChange(tt.change); got != tt.want {
			t.Errorf("AllowsChange(%+v) = %v, want %v", tt.change, got, tt.want)
		}
	}
}

func TestGrant_String(t *testing.T) {
	t.Parallel()

	tests := map[string]domain.Grant{
		"* @ *":                          domain.FullGrant(),
		"- @ - storages: -":              {},
		"issues:read issues:write @ OPS": grant(t, false, []string{"issues:write"}, false, []string{"ops"}),
	}

	for want, g := range tests {
		if got := g.String(); got != want {
			t.Errorf("String() = %q, want %q", got, want)
		}
	}
}
