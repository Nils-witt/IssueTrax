package service_test

import (
	"errors"
	"slices"
	"testing"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

func TestProjectService_CreatorBecomesMaintainer(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.addProject(t, "TRAX", "IssueTrax")

	members, err := f.projects.ListMembers(t.Context(), "trax")
	if err != nil || len(members) != 1 || members[0].User.ID != testActor || members[0].Role != domain.ProjectRoleMaintainer {
		t.Fatalf("ListMembers() = %+v, %v; want the creator as maintainer", members, err)
	}

	// Service accounts that create projects do not become members.
	bot := f.addUser(t, "bot")
	bot.Issuer = domain.ServiceAccountIssuer

	if _, err := f.projects.Create(t.Context(), bot, port.CreateProjectInput{Key: "OPS", Name: "Ops"}); err != nil {
		t.Fatal(err)
	}

	if members, _ := f.projects.ListMembers(t.Context(), "OPS"); len(members) != 0 {
		t.Fatalf("bot-created project members = %+v, want none", members)
	}
}

func TestProjectService_SetAndRemoveMember(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.addProject(t, "TRAX", "IssueTrax")
	bob, zoe := f.addUser(t, "bob"), f.addUser(t, "Zoe")
	me := f.tester(t)
	f.changes.take()

	for _, u := range []domain.User{zoe, bob} {
		if _, err := f.projects.SetMember(t.Context(), me, "TRAX", u.ID, "viewer"); err != nil {
			t.Fatal(err)
		}
	}

	got, err := f.projects.SetMember(t.Context(), me, "TRAX", bob.ID, "Editor")
	if err != nil || got.Role != domain.ProjectRoleEditor || got.User.DisplayName != "bob" {
		t.Fatalf("SetMember(editor) = %+v, %v", got, err)
	}

	// Setting the same role again changes nothing and records nothing.
	if _, err := f.projects.SetMember(t.Context(), me, "TRAX", bob.ID, "editor"); err != nil {
		t.Fatal(err)
	}

	members, err := f.projects.ListMembers(t.Context(), "TRAX")
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, m := range members {
		names = append(names, m.User.DisplayName+":"+string(m.Role))
	}

	if want := []string{"bob:editor", "Tester:maintainer", "Zoe:viewer"}; !slices.Equal(names, want) {
		t.Fatalf("members = %v, want %v (ordered by name)", names, want)
	}

	if err := f.projects.RemoveMember(t.Context(), me, "TRAX", bob.ID); err != nil {
		t.Fatal(err)
	}

	if err := f.projects.RemoveMember(t.Context(), me, "TRAX", bob.ID); err != nil {
		t.Fatalf("removing a non-member = %v, want nil", err)
	}

	log := f.auditLog(t)
	wantActions(t, log, domain.AuditProjectMember, domain.AuditProjectMember, domain.AuditProjectMember, domain.AuditProjectMember,
		domain.AuditProjectCreate)
	wantChange(t, log[0], "member bob", "editor", "")
	wantChange(t, log[1], "member bob", "viewer", "editor")

	if got := f.changes.take(); len(got) != 4 {
		t.Fatalf("changes = %+v, want one per effective change", got)
	}
}

func TestProjectService_MemberValidation(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.addProject(t, "TRAX", "IssueTrax")
	me := f.tester(t)
	bob := f.addUser(t, "bob")
	bot := f.addUser(t, "bot")
	bot.Issuer = domain.ServiceAccountIssuer

	_, err := f.projects.SetMember(t.Context(), me, "TRAX", bob.ID, "owner")
	wantField(t, err, "role", domain.FieldInvalid)

	_, err = f.projects.SetMember(t.Context(), me, "TRAX", domain.UserID{}, "viewer")
	wantField(t, err, "userId", domain.FieldUnknown)

	if _, err := f.projects.SetMember(t.Context(), me, "NOPE", bob.ID, "viewer"); !errors.Is(err, domain.ErrProjectNotFound) {
		t.Fatalf("SetMember(unknown project) = %v", err)
	}

	if _, err := f.projects.SetMember(t.Context(), bot, "TRAX", bob.ID, "viewer"); !errors.Is(err, domain.ErrSessionRequired) {
		t.Fatalf("SetMember by a bot = %v, want ErrSessionRequired", err)
	}

	if err := f.projects.RemoveMember(t.Context(), bot, "TRAX", bob.ID); !errors.Is(err, domain.ErrSessionRequired) {
		t.Fatalf("RemoveMember by a bot = %v, want ErrSessionRequired", err)
	}

	none := "none"
	if _, err := f.projects.Update(t.Context(), bot, "TRAX", port.UpdateProjectInput{DefaultRole: &none}); !errors.Is(err, domain.ErrSessionRequired) {
		t.Fatalf("Update(defaultRole) by a bot = %v, want ErrSessionRequired", err)
	}

	p, err := f.projects.Update(t.Context(), me, "TRAX", port.UpdateProjectInput{DefaultRole: &none})
	if err != nil || p.DefaultRole != domain.ProjectRoleNone {
		t.Fatalf("Update(defaultRole) = %+v, %v", p, err)
	}

	wantChange(t, f.auditLog(t)[0], "defaultRole", "editor", "none")
}

func TestAuthService_AuthenticateGrantsByProjectRole(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	token, ada := f.login(t)

	f.addProject(t, "OPEN", "Open")
	f.addProject(t, "SEC", "Secret")

	none := "none"
	if _, err := f.projects.Update(t.Context(), f.tester(t), "SEC", port.UpdateProjectInput{DefaultRole: &none}); err != nil {
		t.Fatal(err)
	}

	_, g, err := f.auth.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}

	if !g.Allowed(domain.ScopeIssuesWrite, "OPEN") || g.AllowsProject("SEC") {
		t.Fatalf("grant = %+v, want editor of OPEN only", g)
	}

	if _, err := f.projects.SetMember(t.Context(), f.tester(t), "SEC", ada.ID, "viewer"); err != nil {
		t.Fatal(err)
	}

	_, g, _ = f.auth.Authenticate(t.Context(), token)
	if !g.Allowed(domain.ScopeIssuesRead, "SEC") || g.Allowed(domain.ScopeIssuesWrite, "SEC") {
		t.Fatalf("grant = %+v, want viewer of SEC", g)
	}
}
