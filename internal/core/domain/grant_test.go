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

func TestGrant_CheckGrantableBy(t *testing.T) {
	t.Parallel()

	closed, open, child := domain.StorageID{1}, domain.StorageID{2}, domain.StorageID{3}
	paths := map[domain.StorageID][]domain.StorageID{closed: {closed}, open: {open}, child: {open, child}}

	// An editor of TRAX and of the storage "open" (and so of its child),
	// without any role in OPS or "closed".
	person := domain.PersonGrant(
		map[domain.ProjectKey]domain.ProjectRole{"TRAX": domain.ProjectRoleEditor},
		map[domain.StorageID]domain.ProjectRole{open: domain.ProjectRoleEditor},
	)

	storages := func(t *testing.T, scopes []string, all bool, ids ...domain.StorageID) domain.Grant {
		t.Helper()

		raw := make([]string, 0, len(ids))
		for _, id := range ids {
			raw = append(raw, id.String())
		}

		g, err := domain.NewGrant(domain.GrantParams{Scopes: scopes, AllProjects: true, AllStorages: all, Storages: raw})
		if err != nil {
			t.Fatal(err)
		}

		return g
	}

	tests := []struct {
		name  string
		grant domain.Grant
		want  map[string]string
	}{
		{name: "global scopes reach everything", grant: grant(t, false, []string{"catalog:write", "users:read"}, true, nil)},
		{name: "what the role allows", grant: grant(t, false, []string{"issues:write"}, false, []string{"TRAX"})},
		{
			name: "above the role", grant: grant(t, false, []string{"projects:write"}, false, []string{"TRAX"}),
			want: map[string]string{"projects": domain.FieldOutOfRange},
		},
		{
			name: "project without a role", grant: grant(t, false, []string{"issues:read"}, false, []string{"TRAX", "OPS"}),
			want: map[string]string{"projects": domain.FieldOutOfRange},
		},
		{
			name: "every project", grant: grant(t, false, []string{"issues:read"}, true, nil),
			want: map[string]string{"projects": domain.FieldOutOfRange},
		},
		{
			name: "every scope everywhere", grant: domain.FullGrant(),
			want: map[string]string{"projects": domain.FieldOutOfRange, "storages": domain.FieldOutOfRange},
		},
		{name: "storage read within a role", grant: storages(t, []string{"storage:read"}, false, open, child)},
		{
			// A key with storage:write is maintainer there; the editor is not.
			name: "storage write above the role", grant: storages(t, []string{"storage:write"}, false, child),
			want: map[string]string{"storages": domain.FieldOutOfRange},
		},
		{
			name: "storage without a role", grant: storages(t, []string{"storage:read"}, false, closed),
			want: map[string]string{"storages": domain.FieldOutOfRange},
		},
		{
			name: "every storage", grant: storages(t, []string{"storage:read"}, true),
			want: map[string]string{"storages": domain.FieldOutOfRange},
		},
		{
			name: "unknown storage", grant: storages(t, []string{"storage:read"}, false, domain.StorageID{9}),
			want: map[string]string{"storages": domain.FieldOutOfRange},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.grant.CheckGrantableBy(person, paths)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("CheckGrantableBy() = %v, want nil", err)
				}

				return
			}

			wantFields(t, err, tt.want)
		})
	}

	t.Run("admins may grant anything", func(t *testing.T) {
		t.Parallel()

		for _, tt := range tests {
			if err := tt.grant.CheckGrantableBy(domain.FullGrant(), paths); err != nil && tt.name != "unknown storage" {
				t.Errorf("%s: CheckGrantableBy(admin) = %v", tt.name, err)
			}
		}
	})
}
