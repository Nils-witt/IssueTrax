package storagetest

import (
	"maps"
	"slices"
	"testing"
	"time"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

func testProjectMembersLifecycle(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ctx := t.Context()
	p, other := project(t, r, "TRAX", "IssueTrax"), project(t, r, "OPS", "Ops")
	ada, bob := user(t, r, "ada"), user(t, r, "bob")

	_, err := r.ProjectMembers.Get(ctx, p.ID, ada.ID)
	wantErr(t, err, domain.ErrProjectMemberNotFound)

	m := domain.ProjectMember{Project: p.ID, User: ada.ID, Role: domain.ProjectRoleViewer, CreatedAt: now}
	must(t, r.ProjectMembers.Put(ctx, m))
	must(t, r.ProjectMembers.Put(ctx, domain.ProjectMember{Project: p.ID, User: bob.ID, Role: domain.ProjectRoleEditor, CreatedAt: now}))
	must(t, r.ProjectMembers.Put(ctx, domain.ProjectMember{Project: other.ID, User: bob.ID, Role: domain.ProjectRoleEditor, CreatedAt: now}))

	// Replacing keeps when the membership began.
	must(t, r.ProjectMembers.Put(ctx, domain.ProjectMember{
		Project: p.ID, User: ada.ID, Role: domain.ProjectRoleMaintainer, CreatedAt: now.Add(time.Hour),
	}))

	got, err := r.ProjectMembers.Get(ctx, p.ID, ada.ID)
	must(t, err)

	if want := (domain.ProjectMember{Project: p.ID, User: ada.ID, Role: domain.ProjectRoleMaintainer, CreatedAt: now}); got != want {
		t.Fatalf("Get() = %+v, want %+v", got, want)
	}

	members, err := r.ProjectMembers.List(ctx, p.ID)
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

	wantErr(t, r.ProjectMembers.Put(ctx, domain.ProjectMember{
		Project: domain.ProjectID(newID()), User: ada.ID, Role: domain.ProjectRoleViewer, CreatedAt: now,
	}), domain.ErrProjectNotFound)
	wantErr(t, r.ProjectMembers.Put(ctx, domain.ProjectMember{
		Project: p.ID, User: domain.UserID(newID()), Role: domain.ProjectRoleViewer, CreatedAt: now,
	}), domain.ErrUserNotFound)

	must(t, r.ProjectMembers.Delete(ctx, p.ID, ada.ID))
	must(t, r.ProjectMembers.Delete(ctx, p.ID, ada.ID))

	_, err = r.ProjectMembers.Get(ctx, p.ID, ada.ID)
	wantErr(t, err, domain.ErrProjectMemberNotFound)

	if members, _ := r.ProjectMembers.List(ctx, p.ID); len(members) != 1 {
		t.Fatalf("List() after Delete() = %+v, want only bob", members)
	}

	if empty, err := r.ProjectMembers.List(ctx, domain.ProjectID(newID())); err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("List(unknown) = %#v, %v, want empty", empty, err)
	}
}

func testProjectMembersEffectiveRoles(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ctx := t.Context()

	open := project(t, r, "OPEN", "Open")
	closed := project(t, r, "CLOSED", "Closed")
	read := project(t, r, "READ", "Read")

	closed.DefaultRole = domain.ProjectRoleNone
	must(t, r.Projects.Update(ctx, closed))

	read.DefaultRole = domain.ProjectRoleViewer
	must(t, r.Projects.Update(ctx, read))

	ada, bob := user(t, r, "ada"), user(t, r, "bob")
	must(t, r.ProjectMembers.Put(ctx, domain.ProjectMember{Project: closed.ID, User: ada.ID, Role: domain.ProjectRoleViewer, CreatedAt: now}))
	must(t, r.ProjectMembers.Put(ctx, domain.ProjectMember{Project: open.ID, User: ada.ID, Role: domain.ProjectRoleViewer, CreatedAt: now}))
	must(t, r.ProjectMembers.Put(ctx, domain.ProjectMember{Project: read.ID, User: ada.ID, Role: domain.ProjectRoleMaintainer, CreatedAt: now}))

	tests := []struct {
		user domain.UserID
		want map[domain.ProjectKey]domain.ProjectRole
	}{
		// A membership below the default role does not lower it.
		{ada.ID, map[domain.ProjectKey]domain.ProjectRole{"OPEN": "editor", "CLOSED": "viewer", "READ": "maintainer"}},
		{bob.ID, map[domain.ProjectKey]domain.ProjectRole{"OPEN": "editor", "READ": "viewer"}},
	}
	for _, tt := range tests {
		got, err := r.ProjectMembers.EffectiveRoles(ctx, tt.user)
		must(t, err)

		if !maps.Equal(got, tt.want) {
			t.Errorf("EffectiveRoles(%s) = %v, want %v", tt.user, got, tt.want)
		}
	}
}
