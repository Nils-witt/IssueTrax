package storagetest

import (
	"maps"
	"slices"
	"testing"
	"time"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

func testStoragesPaths(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	root := storage(t, r, nil, "Root")
	mid := storage(t, r, &root, "Mid")
	leaf := storage(t, r, &mid, "Leaf")
	unknown := domain.StorageID(newID())

	got, err := r.Storages.Paths(t.Context(), []domain.StorageID{leaf.ID, root.ID, unknown, leaf.ID})
	must(t, err)

	want := map[domain.StorageID][]domain.StorageID{
		leaf.ID: {root.ID, mid.ID, leaf.ID},
		root.ID: {root.ID},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("Paths() = %v, want %v", got, want)
	}

	if none, err := r.Storages.Paths(t.Context(), nil); err != nil || len(none) != 0 {
		t.Fatalf("Paths(nil) = %v, %v, want empty", none, err)
	}
}

func testStoragesListChildrenWithinAccess(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ctx := t.Context()
	a := storage(t, r, nil, "A")
	b := storage(t, r, nil, "B")
	aRoom := storage(t, r, &a, "A room")
	aShelf := storage(t, r, &aRoom, "A shelf")
	storage(t, r, &aRoom, "A box")
	bRoom := storage(t, r, &b, "B room")

	names := func(parent *domain.StorageID, access domain.StorageAccess) ([]string, int64) {
		t.Helper()

		got, err := r.Storages.ListChildren(ctx, parent, access, firstPage(t, 0))
		must(t, err)

		var names []string
		for _, s := range got.Items {
			names = append(names, s.Name)
		}

		return names, got.Total
	}

	tests := []struct {
		name   string
		parent *domain.StorageID
		access domain.StorageAccess
		want   []string
	}{
		{"all roots", nil, domain.AllStorageAccess(), []string{"A", "B"}},
		{"nothing", nil, domain.StorageAccess{}, nil},
		{"topmost of nested grants", nil, domain.StorageAccessTo(aRoom.ID, aShelf.ID, bRoom.ID), []string{"A room", "B room"}},
		{"root grant", nil, domain.StorageAccessTo(b.ID), []string{"B"}},
		{"children within access", &aRoom.ID, domain.StorageAccessTo(aRoom.ID), []string{"A box", "A shelf"}},
		{"children outside access", &a.ID, domain.StorageAccessTo(b.ID), nil},
	}
	for _, tt := range tests {
		got, total := names(tt.parent, tt.access)
		if !slices.Equal(got, tt.want) || total != int64(len(tt.want)) {
			t.Errorf("%s: ListChildren() = %v (total %d), want %v", tt.name, got, total, tt.want)
		}
	}
}

func testStorageMembersLifecycle(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ctx := t.Context()
	st, other := storage(t, r, nil, "Warehouse"), storage(t, r, nil, "Lab")
	ada, bob := user(t, r, "ada"), user(t, r, "bob")

	_, err := r.StorageMembers.Get(ctx, st.ID, ada.ID)
	wantErr(t, err, domain.ErrStorageMemberNotFound)

	must(t, r.StorageMembers.Put(ctx, domain.StorageMember{Storage: st.ID, User: ada.ID, Role: domain.ProjectRoleViewer, CreatedAt: now}))
	must(t, r.StorageMembers.Put(ctx, domain.StorageMember{Storage: st.ID, User: bob.ID, Role: domain.ProjectRoleEditor, CreatedAt: now}))
	must(t, r.StorageMembers.Put(ctx, domain.StorageMember{Storage: other.ID, User: bob.ID, Role: domain.ProjectRoleEditor, CreatedAt: now}))

	// Replacing keeps when the membership began.
	must(t, r.StorageMembers.Put(ctx, domain.StorageMember{
		Storage: st.ID, User: ada.ID, Role: domain.ProjectRoleMaintainer, CreatedAt: now.Add(time.Hour),
	}))

	got, err := r.StorageMembers.Get(ctx, st.ID, ada.ID)
	must(t, err)

	if want := (domain.StorageMember{Storage: st.ID, User: ada.ID, Role: domain.ProjectRoleMaintainer, CreatedAt: now}); got != want {
		t.Fatalf("Get() = %+v, want %+v", got, want)
	}

	members, err := r.StorageMembers.List(ctx, st.ID)
	must(t, err)

	users := make([]string, 0, len(members))
	for _, m := range members {
		users = append(users, m.User.String())
	}

	slices.Sort(users)

	want := []string{ada.ID.String(), bob.ID.String()}
	slices.Sort(want)

	if !slices.Equal(users, want) {
		t.Fatalf("List() users = %v, want %v", users, want)
	}

	wantErr(t, r.StorageMembers.Put(ctx, domain.StorageMember{
		Storage: domain.StorageID(newID()), User: ada.ID, Role: domain.ProjectRoleViewer, CreatedAt: now,
	}), domain.ErrStorageNotFound)
	wantErr(t, r.StorageMembers.Put(ctx, domain.StorageMember{
		Storage: st.ID, User: domain.UserID(newID()), Role: domain.ProjectRoleViewer, CreatedAt: now,
	}), domain.ErrUserNotFound)

	must(t, r.StorageMembers.Delete(ctx, st.ID, ada.ID))
	must(t, r.StorageMembers.Delete(ctx, st.ID, ada.ID))

	_, err = r.StorageMembers.Get(ctx, st.ID, ada.ID)
	wantErr(t, err, domain.ErrStorageMemberNotFound)

	if members, _ := r.StorageMembers.List(ctx, st.ID); len(members) != 1 {
		t.Fatalf("List() after Delete() = %+v, want only bob", members)
	}

	if empty, err := r.StorageMembers.List(ctx, domain.StorageID(newID())); err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("List(unknown) = %#v, %v, want empty", empty, err)
	}
}

func testStorageMembersDirectRoles(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ctx := t.Context()

	open := storage(t, r, nil, "Open")
	closed := storage(t, r, nil, "Closed")
	room := storage(t, r, &closed, "Room")
	read := storage(t, r, &closed, "Read")

	closed.DefaultRole = domain.ProjectRoleNone
	must(t, r.Storages.Update(ctx, closed))

	read.DefaultRole = domain.ProjectRoleViewer
	must(t, r.Storages.Update(ctx, read))

	ada, bob := user(t, r, "ada"), user(t, r, "bob")
	must(t, r.StorageMembers.Put(ctx, domain.StorageMember{Storage: room.ID, User: ada.ID, Role: domain.ProjectRoleEditor, CreatedAt: now}))
	must(t, r.StorageMembers.Put(ctx, domain.StorageMember{Storage: open.ID, User: ada.ID, Role: domain.ProjectRoleViewer, CreatedAt: now}))

	editor := domain.ProjectRoleEditor

	tests := []struct {
		user domain.UserID
		want map[domain.StorageID]domain.ProjectRole
	}{
		// A membership below the default role does not lower it.
		{ada.ID, map[domain.StorageID]domain.ProjectRole{open.ID: editor, room.ID: editor, read.ID: domain.ProjectRoleViewer}},
		{bob.ID, map[domain.StorageID]domain.ProjectRole{open.ID: editor, read.ID: domain.ProjectRoleViewer}},
	}
	for _, tt := range tests {
		got, err := r.StorageMembers.DirectRoles(ctx, tt.user)
		must(t, err)

		if !maps.Equal(got, tt.want) {
			t.Errorf("DirectRoles(%s) = %v, want %v", tt.user, got, tt.want)
		}
	}
}

func testStorageItemsSearchWithinAccess(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	a := storage(t, r, nil, "A")
	aRoom := storage(t, r, &a, "A room")
	b := storage(t, r, nil, "B")
	typ := itemType(t, r, switchName)

	storageItem(t, r, a, typ, "in a")
	storageItem(t, r, aRoom, typ, "in a room")
	storageItem(t, r, b, typ, "in b")

	tests := []struct {
		access domain.StorageAccess
		want   []string
	}{
		{domain.AllStorageAccess(), []string{"in a", "in a room", "in b"}},
		{domain.StorageAccessTo(a.ID), []string{"in a", "in a room"}},
		{domain.StorageAccessTo(aRoom.ID, b.ID), []string{"in a room", "in b"}},
		{domain.StorageAccess{}, []string{}},
	}
	for _, tt := range tests {
		page, err := r.StorageItems.Search(t.Context(), tt.access, port.StorageItemFilter{}, firstPage(t, 0))
		must(t, err)

		if got := itemNames(page.Items); !slices.Equal(got, tt.want) || page.Total != int64(len(tt.want)) {
			t.Errorf("Search(%+v) = %v (total %d), want %v", tt.access, got, page.Total, tt.want)
		}
	}
}
