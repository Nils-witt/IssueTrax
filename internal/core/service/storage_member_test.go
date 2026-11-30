package service_test

import (
	"slices"
	"testing"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// personGrant returns what u may do, as AuthService.Authenticate computes it
// for people who are not admins.
func (f *fixture) personGrant(t *testing.T, u domain.User) domain.Grant {
	t.Helper()

	roles, err := f.repos.StorageMembers.DirectRoles(t.Context(), u.ID)
	if err != nil {
		t.Fatal(err)
	}

	return domain.PersonGrant(nil, roles)
}

// restrictedTree builds Warehouse (default none) > Room > Shelf, with
// Tester as the warehouse's maintainer, and an open Lab next to it.
func (f *fixture) restrictedTree(t *testing.T) (warehouse, room, shelf, lab port.StorageView) {
	t.Helper()

	warehouse = f.addStorage(t, nil, "Warehouse")
	room = f.addStorage(t, &warehouse, "Room")
	shelf = f.addStorage(t, &room, "Shelf")
	lab = f.addStorage(t, nil, "Lab")

	if _, err := f.storages.Update(t.Context(), testPerson, domain.FullGrant(), warehouse.ID, port.UpdateStorageInput{DefaultRole: new("none")}); err != nil {
		t.Fatal(err)
	}

	return warehouse, room, shelf, lab
}

func storageNames(views []port.StorageView) []string {
	names := make([]string, 0, len(views))
	for _, v := range views {
		names = append(names, v.Name+":"+string(v.Role))
	}

	return names
}

func TestStorageService_CreatorOfRootBecomesMaintainer(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	bob := f.addUser(t, "bob")

	root, err := f.storages.Create(t.Context(), bob, f.personGrant(t, bob), port.CreateStorageInput{Name: "Garage", DefaultRole: "none"})
	if err != nil || root.Role != domain.ProjectRoleMaintainer || root.DefaultRole != domain.ProjectRoleNone {
		t.Fatalf("Create(root) = %+v, %v; want bob as maintainer", root, err)
	}

	child, err := f.storages.Create(t.Context(), bob, f.personGrant(t, bob), port.CreateStorageInput{Name: "Shelf", ParentID: &root.ID})
	if err != nil || child.Role != domain.ProjectRoleMaintainer || child.DefaultRole != domain.ProjectRoleNone {
		t.Fatalf("Create(child) = %+v, %v; want inherited maintainer", child, err)
	}

	if members, _ := f.storages.ListMembers(t.Context(), f.personGrant(t, bob), child.ID); len(members) != 0 {
		t.Fatalf("child members = %+v, want none (inherited only)", members)
	}

	members, err := f.storages.ListMembers(t.Context(), f.personGrant(t, bob), root.ID)
	if err != nil || len(members) != 1 || members[0].User.ID != bob.ID || members[0].Role != domain.ProjectRoleMaintainer {
		t.Fatalf("root members = %+v, %v; want bob as maintainer", members, err)
	}

	// Others do not see a storage whose default role is none.
	zoe := f.addUser(t, "zoe")
	_, err = f.storages.Get(t.Context(), f.personGrant(t, zoe), child.ID)
	wantCode(t, err, domain.CodeStorageNotFound)
}

func TestStorageService_ServiceAccountsAreNoMembers(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	// Service accounts that create root storages do not become members.
	bot := f.addUser(t, "bot")
	bot.Issuer = domain.ServiceAccountIssuer

	byBot, err := f.storages.Create(t.Context(), bot, domain.FullGrant(), port.CreateStorageInput{Name: "Bot"})
	if err != nil || byBot.Role != domain.ProjectRoleMaintainer {
		t.Fatalf("Create(by bot) = %+v, %v", byBot, err)
	}

	if members, _ := f.storages.ListMembers(t.Context(), domain.FullGrant(), byBot.ID); len(members) != 0 {
		t.Fatalf("bot-created storage members = %+v, want none", members)
	}
}

func TestStorageService_RolesAreInherited(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	warehouse, room, shelf, _ := f.restrictedTree(t)
	bob := f.addUser(t, "bob")
	me := f.tester(t)

	// Without a role bob only sees the open lab.
	roots, err := f.storages.List(t.Context(), f.personGrant(t, bob), nil, firstPage(t, 0))
	if err != nil || !slices.Equal(storageNames(roots.Items), []string{"Lab:editor"}) || roots.Total != 1 {
		t.Fatalf("List(roots) = %v (total %d), %v; want only the lab", storageNames(roots.Items), roots.Total, err)
	}

	_, err = f.storages.List(t.Context(), f.personGrant(t, bob), &warehouse.ID, firstPage(t, 0))
	wantCode(t, err, domain.CodeStorageNotFound)

	if _, err := f.storages.SetMember(t.Context(), me, f.personGrant(t, me), room.ID, bob.ID, "viewer"); err != nil {
		t.Fatal(err)
	}

	// A role on the room shows it as a topmost storage, with its subtree.
	g := f.personGrant(t, bob)

	roots, err = f.storages.List(t.Context(), g, nil, firstPage(t, 0))
	if err != nil || !slices.Equal(storageNames(roots.Items), []string{"Lab:editor", "Room:viewer"}) {
		t.Fatalf("List(roots) = %v, %v; want the lab and the room", storageNames(roots.Items), err)
	}

	children, err := f.storages.List(t.Context(), g, &room.ID, firstPage(t, 0))
	if err != nil || !slices.Equal(storageNames(children.Items), []string{"Shelf:viewer"}) {
		t.Fatalf("List(room) = %v, %v; want the inherited shelf", storageNames(children.Items), err)
	}

	got, err := f.storages.Get(t.Context(), g, shelf.ID)
	if err != nil || got.Role != domain.ProjectRoleViewer {
		t.Fatalf("Get(shelf) = %+v, %v; want viewer", got, err)
	}

	_, err = f.storages.Get(t.Context(), g, warehouse.ID)
	wantCode(t, err, domain.CodeStorageNotFound)

	// Viewers may not add storages, rename them or manage members.
	_, err = f.storages.Create(t.Context(), bob, g, port.CreateStorageInput{Name: "Box", ParentID: &shelf.ID})
	wantCode(t, err, domain.CodeStorageRoleRequired)

	_, err = f.storages.Update(t.Context(), bob, g, shelf.ID, port.UpdateStorageInput{Name: new("Rack")})
	wantCode(t, err, domain.CodeStorageRoleRequired)

	_, err = f.storages.SetMember(t.Context(), bob, g, shelf.ID, bob.ID, "maintainer")
	wantCode(t, err, domain.CodeStorageRoleRequired)

	// A parent bob cannot see is reported like an unknown one.
	_, err = f.storages.Create(t.Context(), bob, g, port.CreateStorageInput{Name: "Box", ParentID: &warehouse.ID})
	wantField(t, err, "parentId", domain.FieldInvalid)

	// The maintainer of the warehouse is maintainer of everything in it.
	got, err = f.storages.Get(t.Context(), f.personGrant(t, me), shelf.ID)
	if err != nil || got.Role != domain.ProjectRoleMaintainer {
		t.Fatalf("Get(shelf) as warehouse maintainer = %+v, %v", got, err)
	}
}

func TestStorageService_MaintainerActions(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	warehouse, room, shelf, lab := f.restrictedTree(t)
	bob := f.addUser(t, "bob")
	me := f.tester(t)

	if _, err := f.storages.SetMember(t.Context(), me, f.personGrant(t, me), room.ID, bob.ID, "editor"); err != nil {
		t.Fatal(err)
	}

	g := f.personGrant(t, bob)

	box, err := f.storages.Create(t.Context(), bob, g, port.CreateStorageInput{Name: "Box", ParentID: &shelf.ID})
	if err != nil || box.Role != domain.ProjectRoleEditor {
		t.Fatalf("Create() as editor = %+v, %v", box, err)
	}

	// Moving needs maintainer on the storage and editor on the target.
	_, err = f.storages.Update(t.Context(), bob, g, box.ID, port.UpdateStorageInput{Parent: moveTo(&room)})
	wantCode(t, err, domain.CodeStorageRoleRequired)

	if _, err := f.storages.SetMember(t.Context(), me, f.personGrant(t, me), box.ID, bob.ID, "maintainer"); err != nil {
		t.Fatal(err)
	}

	g = f.personGrant(t, bob)

	_, err = f.storages.Update(t.Context(), bob, g, box.ID, port.UpdateStorageInput{Parent: moveTo(&warehouse)})
	wantField(t, err, "parentId", domain.FieldInvalid)

	moved, err := f.storages.Update(t.Context(), bob, g, box.ID, port.UpdateStorageInput{Parent: moveTo(&lab)})
	if err != nil || moved.ParentID == nil || *moved.ParentID != lab.ID {
		t.Fatalf("Update(move to lab) = %+v, %v", moved, err)
	}

	// Service accounts may not change who may do what.
	bot := f.addUser(t, "bot")
	bot.Issuer = domain.ServiceAccountIssuer

	_, err = f.storages.Update(t.Context(), bot, domain.FullGrant(), room.ID, port.UpdateStorageInput{DefaultRole: new("viewer")})
	wantCode(t, err, domain.CodeSessionRequired)

	_, err = f.storages.SetMember(t.Context(), bot, domain.FullGrant(), room.ID, bob.ID, "viewer")
	wantCode(t, err, domain.CodeSessionRequired)

	// Moving to the root keeps the mover in charge.
	f.changes.take()

	top, err := f.storages.Update(t.Context(), bob, g, box.ID, port.UpdateStorageInput{Parent: moveTo(nil)})
	if err != nil || top.ParentID != nil || top.Role != domain.ProjectRoleMaintainer {
		t.Fatalf("Update(move to root) = %+v, %v; want bob still maintainer", top, err)
	}

	entries := f.auditLog(t)
	wantChange(t, entries[0], "parent", lab.ID.String(), "")
}

func TestStorageService_MemberAudit(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	_, room, _, _ := f.restrictedTree(t)
	bob := f.addUser(t, "bob")
	me := f.tester(t)
	f.changes.take()

	if _, err := f.storages.SetMember(t.Context(), me, domain.FullGrant(), room.ID, bob.ID, "viewer"); err != nil {
		t.Fatal(err)
	}

	// The same role again changes nothing.
	if _, err := f.storages.SetMember(t.Context(), me, domain.FullGrant(), room.ID, bob.ID, "viewer"); err != nil {
		t.Fatal(err)
	}

	entries := f.auditLog(t)
	if entries[0].Action != domain.AuditStorageMember || entries[0].TargetID != room.ID.String() || entries[1].Action == domain.AuditStorageMember {
		t.Fatalf("audit entries = %+v, want one storage.member for the room", entries[:2])
	}

	wantChange(t, entries[0], "member bob", "", "viewer")

	if err := f.storages.RemoveMember(t.Context(), me, domain.FullGrant(), room.ID, bob.ID); err != nil {
		t.Fatal(err)
	}

	if err := f.storages.RemoveMember(t.Context(), me, domain.FullGrant(), room.ID, bob.ID); err != nil {
		t.Fatalf("removing a non-member = %v, want nil", err)
	}

	wantChange(t, f.auditLog(t)[0], "member bob", "viewer", "")

	if got := f.changes.take(); len(got) != 2 {
		t.Fatalf("changes = %v, want one per membership change", got)
	}
}

func TestStorageItemService_FollowsStorageRoles(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	sw := f.addType(t, nil, port.CreateItemTypeInput{Name: "Switch"})
	warehouse, room, shelf, lab := f.restrictedTree(t)
	bob := f.addUser(t, "bob")
	me := f.tester(t)

	hidden := f.addItem(t, warehouse, sw, "Hidden switch", nil)
	onShelf := f.addItem(t, shelf, sw, "Shelf switch", nil)
	inLab := f.addItem(t, lab, sw, "Lab switch", nil)

	if _, err := f.storages.SetMember(t.Context(), me, domain.FullGrant(), room.ID, bob.ID, "viewer"); err != nil {
		t.Fatal(err)
	}

	g := f.personGrant(t, bob)

	found, err := f.items.Search(t.Context(), g, port.StorageItemFilter{}, firstPage(t, 0))
	if err != nil || !slices.Equal(itemNames(found.Items), []string{"Lab switch", "Shelf switch"}) {
		t.Fatalf("Search() = %v, %v; want only items in reachable storages", itemNames(found.Items), err)
	}

	got, err := f.items.Get(t.Context(), g, onShelf.ID)
	if err != nil || got.Role != domain.ProjectRoleViewer {
		t.Fatalf("Get(shelf item) = %+v, %v; want viewer", got.Role, err)
	}

	_, err = f.items.Get(t.Context(), g, hidden.ID)
	wantCode(t, err, domain.CodeStorageItemNotFound)

	_, err = f.items.ListInStorage(t.Context(), g, warehouse.ID, port.StorageItemFilter{Recursive: true}, firstPage(t, 0))
	wantCode(t, err, domain.CodeStorageNotFound)

	// Viewers may not change items.
	_, err = f.items.Update(t.Context(), bob.ID, g, onShelf.ID, port.UpdateStorageItemInput{Name: new("x")})
	wantCode(t, err, domain.CodeStorageRoleRequired)
	wantCode(t, f.items.Delete(t.Context(), bob.ID, g, onShelf.ID), domain.CodeStorageRoleRequired)

	// Editors of the lab may not move its items into storages they only see,
	// nor into ones they do not see at all.
	_, err = f.items.Update(t.Context(), bob.ID, g, inLab.ID, port.UpdateStorageItemInput{StorageID: &shelf.ID})
	wantCode(t, err, domain.CodeStorageRoleRequired)

	_, err = f.items.Update(t.Context(), bob.ID, g, inLab.ID, port.UpdateStorageItemInput{StorageID: &warehouse.ID})
	wantField(t, err, "storageId", domain.FieldInvalid)

	if _, err := f.storages.SetMember(t.Context(), me, domain.FullGrant(), room.ID, bob.ID, "editor"); err != nil {
		t.Fatal(err)
	}

	g = f.personGrant(t, bob)

	moved, err := f.items.Update(t.Context(), bob.ID, g, inLab.ID, port.UpdateStorageItemInput{StorageID: &shelf.ID})
	if err != nil || moved.StorageID != shelf.ID || moved.Role != domain.ProjectRoleEditor {
		t.Fatalf("Update(move) as editor = %+v, %v", moved.StorageID, err)
	}

	// API keys limited to some storages only reach their subtrees.
	key := domain.Grant{AllScopes: true, AllProjects: true, Storages: []domain.StorageID{room.ID}}

	found, err = f.items.Search(t.Context(), key, port.StorageItemFilter{}, firstPage(t, 0))
	if err != nil || !slices.Equal(itemNames(found.Items), []string{"Lab switch", "Shelf switch"}) {
		t.Fatalf("Search(key) = %v, %v; want the items under the room", itemNames(found.Items), err)
	}

	_, err = f.storages.Create(t.Context(), bob, key, port.CreateStorageInput{Name: "New root"})
	wantCode(t, err, domain.CodeStorageRoleRequired)
}
