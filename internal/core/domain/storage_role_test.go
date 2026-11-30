package domain_test

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

func storageIDs(n int) []domain.StorageID {
	ids := make([]domain.StorageID, n)
	for i := range ids {
		ids[i] = domain.StorageID(uuid.New())
	}

	return ids
}

func TestStorageRoleAlong(t *testing.T) {
	t.Parallel()

	ids := storageIDs(3)
	root, room, shelf := ids[0], ids[1], ids[2]
	roles := map[domain.StorageID]domain.ProjectRole{root: domain.ProjectRoleViewer, room: domain.ProjectRoleMaintainer}

	tests := []struct {
		path []domain.StorageID
		want domain.ProjectRole
	}{
		{[]domain.StorageID{root}, domain.ProjectRoleViewer},
		{[]domain.StorageID{root, room}, domain.ProjectRoleMaintainer},
		// Inherited down the tree.
		{[]domain.StorageID{root, room, shelf}, domain.ProjectRoleMaintainer},
		{[]domain.StorageID{shelf}, domain.ProjectRoleNone},
		{nil, domain.ProjectRoleNone},
	}

	for _, tt := range tests {
		if got := domain.StorageRoleAlong(roles, tt.path); got != tt.want {
			t.Errorf("StorageRoleAlong(%v) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestStorageAccess_Reaches(t *testing.T) {
	t.Parallel()

	ids := storageIDs(3)
	root, room, other := ids[0], ids[1], ids[2]
	access := domain.StorageAccessTo(room, room)

	if !access.Reaches([]domain.StorageID{root, room}) || !access.Reaches([]domain.StorageID{root, room, other}) {
		t.Error("access does not reach the granted storage and its subtree")
	}

	if access.Reaches([]domain.StorageID{root}) || access.Reaches([]domain.StorageID{other}) {
		t.Error("access reaches an ancestor or an unrelated storage")
	}

	if got := access.Roots(); !slices.Equal(got, []domain.StorageID{room}) {
		t.Errorf("Roots() = %v, want deduplicated [room]", got)
	}

	if (domain.StorageAccess{}).Reaches([]domain.StorageID{root}) || !domain.AllStorageAccess().Reaches(nil) {
		t.Error("zero access reaches something or all access does not reach everything")
	}
}

func TestGrant_StorageRoleIn(t *testing.T) {
	t.Parallel()

	ids := storageIDs(3)
	root, room, other := ids[0], ids[1], ids[2]
	person := domain.PersonGrant(nil, map[domain.StorageID]domain.ProjectRole{
		root: domain.ProjectRoleViewer, room: domain.ProjectRoleEditor, other: domain.ProjectRoleNone,
	})

	if want := []domain.StorageID{root, room}; !slices.Equal(person.Storages, sortedIDs(want)) || person.AllStorages {
		t.Fatalf("person Storages = %v (all %v), want %v", person.Storages, person.AllStorages, want)
	}

	keyRoom := grant(t, false, []string{"storage:write"}, true, nil)
	keyRoom.AllStorages, keyRoom.Storages = false, []domain.StorageID{room}

	tests := []struct {
		name  string
		grant domain.Grant
		path  []domain.StorageID
		want  domain.ProjectRole
	}{
		{"person root", person, []domain.StorageID{root}, domain.ProjectRoleViewer},
		{"person inherited", person, []domain.StorageID{root, room, other}, domain.ProjectRoleEditor},
		{"person elsewhere", person, []domain.StorageID{other}, domain.ProjectRoleNone},
		{"full grant", domain.FullGrant(), []domain.StorageID{other}, domain.ProjectRoleMaintainer},
		{"key in granted subtree", keyRoom, []domain.StorageID{root, room, other}, domain.ProjectRoleMaintainer},
		{"key outside granted subtree", keyRoom, []domain.StorageID{root}, domain.ProjectRoleNone},
		{"read key", grant(t, false, []string{"storage:read"}, true, nil), []domain.StorageID{root}, domain.ProjectRoleViewer},
		{"key without storage scopes", grant(t, false, []string{"issues:read"}, true, nil), []domain.StorageID{root}, domain.ProjectRoleNone},
	}

	for _, tt := range tests {
		if got := tt.grant.StorageRoleIn(tt.path); got != tt.want {
			t.Errorf("%s: StorageRoleIn() = %q, want %q", tt.name, got, tt.want)
		}
	}

	if !person.MayCreateRootStorages() || !domain.FullGrant().MayCreateRootStorages() || keyRoom.MayCreateRootStorages() {
		t.Error("MayCreateRootStorages: want people and keys reaching every storage only")
	}
}

func TestGrant_Storages(t *testing.T) {
	t.Parallel()

	ids := sortedIDs(storageIDs(3))
	a, b, c := ids[0], ids[1], ids[2]

	limited := func(ids ...domain.StorageID) domain.Grant {
		g := grant(t, true, nil, true, nil)
		g.AllStorages, g.Storages = false, ids

		return g
	}

	if got := limited(a, b).Intersect(limited(b, c)); !slices.Equal(got.Storages, []domain.StorageID{b}) || got.AllStorages {
		t.Errorf("Intersect() storages = %v (all %v), want [b]", got.Storages, got.AllStorages)
	}

	if got := domain.FullGrant().Intersect(limited(a)); !slices.Equal(got.Storages, []domain.StorageID{a}) {
		t.Errorf("Intersect(full) storages = %v, want [a]", got.Storages)
	}

	if err := limited(a).CheckWithin(limited(a, b)); err != nil {
		t.Errorf("narrower key: %v", err)
	}

	if err := domain.FullGrant().CheckWithin(limited(a)); err != nil {
		t.Errorf("inheriting key: %v", err)
	}

	wantFields(t, limited(c).CheckWithin(limited(a, b)), map[string]string{"storages": domain.FieldOutOfRange})

	if limited(a).Equal(limited(b)) || !limited(a).Equal(limited(a)) || limited(a).Equal(grant(t, true, nil, true, nil)) {
		t.Error("Equal() ignores storages")
	}

	g, err := domain.NewGrant(domain.GrantParams{AllScopes: true, AllProjects: true, Storages: []string{c.String(), a.String(), a.String()}})
	if err != nil || g.AllStorages || !slices.Equal(g.Storages, []domain.StorageID{a, c}) {
		t.Errorf("NewGrant() storages = %v (all %v), %v; want sorted, unique [a c]", g.Storages, g.AllStorages, err)
	}

	if want := "* @ * storages: " + a.String() + " " + c.String(); g.String() != want {
		t.Errorf("String() = %q, want %q", g.String(), want)
	}
}

func TestNewStorage_DefaultRole(t *testing.T) {
	t.Parallel()

	parent := domain.StorageID(uuid.New())

	tests := []struct {
		name   string
		parent *domain.StorageID
		role   string
		want   domain.ProjectRole
	}{
		{"root defaults to editor", nil, "", domain.ProjectRoleEditor},
		{"child only inherits", &parent, "", domain.ProjectRoleNone},
		{"explicit", &parent, " Viewer ", domain.ProjectRoleViewer},
	}

	for _, tt := range tests {
		s, err := domain.NewStorage(domain.NewStorageParams{ParentID: tt.parent, Name: "Shelf", DefaultRole: tt.role, Now: testNow})
		if err != nil || s.DefaultRole != tt.want {
			t.Errorf("%s: DefaultRole = %q, %v; want %q", tt.name, s.DefaultRole, err, tt.want)
		}
	}

	_, err := domain.NewStorage(domain.NewStorageParams{Name: "Shelf", DefaultRole: "maintainer", Now: testNow})
	wantFields(t, err, map[string]string{"defaultRole": domain.FieldInvalid})

	s, _ := domain.NewStorage(domain.NewStorageParams{Name: "Shelf", Now: testNow})
	later := testNow.Add(1)

	if err := s.Apply(domain.StorageChanges{DefaultRole: new("none")}, later); err != nil || s.DefaultRole != domain.ProjectRoleNone || !s.UpdatedAt.Equal(later) {
		t.Errorf("Apply(defaultRole) = %+v, %v", s, err)
	}

	wantFields(t, s.Apply(domain.StorageChanges{DefaultRole: new("owner")}, later), map[string]string{"defaultRole": domain.FieldInvalid})
}

func sortedIDs(ids []domain.StorageID) []domain.StorageID {
	return domain.StorageAccessTo(ids...).Roots()
}
