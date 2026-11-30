package httpapi_test

import (
	"net/http"
	"testing"
)

type projectRoleJSON struct {
	Key         string `json:"key"`
	DefaultRole string `json:"defaultRole"`
	Role        string `json:"role"`
}

type memberJSON struct {
	User struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
	} `json:"user"`
	Role string `json:"role"`
}

// loginAs signs a new client in as the person subject and returns the
// client and the person's user ID.
func (e *testEnv) loginAs(t *testing.T, subject string, groups ...string) (*http.Client, string) {
	t.Helper()

	e.idp.subject, e.idp.groups = subject, groups

	t.Cleanup(func() { e.idp.subject, e.idp.groups = "", nil })

	c := newClient(t)
	e.login(t, c, "/")

	return c, e.me(t, c)
}

// wantError fails unless r is an error with status and code.
func wantError(t *testing.T, r response, status int, code string) {
	t.Helper()

	if r.status != status || r.errorCode(t) != code {
		t.Fatalf("response = %d %s, want %d %s", r.status, r.body, status, code)
	}
}

func (e *testEnv) projectAs(t *testing.T, c *http.Client, key string) projectRoleJSON {
	t.Helper()

	r := e.do(t, c, http.MethodGet, "/api/projects/"+key, "")
	wantStatus(t, r, http.StatusOK)

	var p projectRoleJSON
	r.json(t, &p)

	return p
}

func TestProjectMembers_Roles(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	ada, adaID := env.loginAs(t, "ada")
	bob, bobID := env.loginAs(t, "bob")
	eve, _ := env.loginAs(t, "eve")

	env.createProject(t, ada, `{"key":"TRAX","name":"IssueTrax"}`)
	env.createIssue(t, ada, `{"title":"First"}`)

	// The creator maintains the project; everyone else edits by default.
	if p := env.projectAs(t, ada, "TRAX"); p.Role != "maintainer" || p.DefaultRole != "editor" {
		t.Fatalf("creator sees %+v, want maintainer of a default-editor project", p)
	}

	if p := env.projectAs(t, bob, "TRAX"); p.Role != "editor" {
		t.Fatalf("bob sees role %q, want editor", p.Role)
	}

	// Editors may not change settings or members.
	wantError(t, env.do(t, bob, http.MethodPatch, "/api/projects/TRAX", `{"name":"Mine"}`), http.StatusForbidden, "project_role_required")

	wantStatus(t, env.do(t, bob, http.MethodPut, "/api/projects/TRAX/members/"+bobID, `{"role":"maintainer"}`), http.StatusForbidden)

	// Close the project, keep bob as a viewer.
	wantStatus(t, env.do(t, ada, http.MethodPatch, "/api/projects/TRAX", `{"defaultRole":"none"}`), http.StatusOK)

	r := env.do(t, ada, http.MethodPut, "/api/projects/TRAX/members/"+bobID, `{"role":"viewer"}`)
	wantStatus(t, r, http.StatusOK)

	var m memberJSON
	if r.json(t, &m); m.Role != "viewer" || m.User.ID != bobID {
		t.Fatalf("PUT member = %+v", m)
	}

	// Viewers read but do not write.
	wantStatus(t, env.do(t, bob, http.MethodGet, "/api/projects/TRAX/issues/1", ""), http.StatusOK)

	wantError(t, env.do(t, bob, http.MethodPost, "/api/projects/TRAX/issues", `{"title":"Nope"}`), http.StatusForbidden, "project_role_required")
	wantError(t, env.do(t, bob, http.MethodPost, "/api/projects/TRAX/issues/1/comments", `{"body":"hi"}`),
		http.StatusForbidden, "project_role_required")

	// Non-members neither see nor reach the project.
	wantError(t, env.do(t, eve, http.MethodGet, "/api/projects/TRAX/issues", ""), http.StatusNotFound, "project_not_found")

	var page pageJSON[projectRoleJSON]
	if env.do(t, eve, http.MethodGet, "/api/projects", "").json(t, &page); page.Total != 0 {
		t.Fatalf("outsider lists %+v, want no projects", page)
	}

	// Members are listed for everyone in the project.
	var members []memberJSON
	env.do(t, bob, http.MethodGet, "/api/projects/TRAX/members", "").json(t, &members)

	if len(members) != 2 || members[0].User.ID != adaID || members[0].Role != "maintainer" || members[1].Role != "viewer" {
		t.Fatalf("members = %+v, want ada (maintainer), bob (viewer)", members)
	}

	// Removing bob leaves bob with the default role: none.
	wantStatus(t, env.do(t, ada, http.MethodDelete, "/api/projects/TRAX/members/"+bobID, ""), http.StatusNoContent)
	wantStatus(t, env.do(t, bob, http.MethodGet, "/api/projects/TRAX", ""), http.StatusNotFound)
}

func TestProjectMembers_AdminsReachEverything(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	ada, _ := env.loginAs(t, "ada")
	env.createProject(t, ada, `{"key":"TRAX","name":"IssueTrax","defaultRole":"none"}`)

	root, _ := env.loginAs(t, "root", testAdminGroup)

	if p := env.projectAs(t, root, "TRAX"); p.Role != "maintainer" {
		t.Fatalf("admin role = %q, want maintainer", p.Role)
	}

	_, bobID := env.loginAs(t, "bob")
	wantStatus(t, env.do(t, root, http.MethodPut, "/api/projects/TRAX/members/"+bobID, `{"role":"editor"}`), http.StatusOK)
}

func TestProjectMembers_Validation(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	ada, _ := env.loginAs(t, "ada")
	env.createProject(t, ada, `{"key":"TRAX","name":"IssueTrax"}`)
	bot, key := env.newBot(t, ada, "ci")

	tests := []struct {
		name, path, body, field string
	}{
		{"unknown role", "/api/projects/TRAX/members/" + env.me(t, ada), `{"role":"owner"}`, "role"},
		{"service account", "/api/projects/TRAX/members/" + bot.ID, `{"role":"viewer"}`, "userId"},
		{"unknown user", "/api/projects/TRAX/members/01900000-0000-7000-8000-000000000000", `{"role":"viewer"}`, "userId"},
		{"bad id", "/api/projects/TRAX/members/nope", `{"role":"viewer"}`, "userId"},
	}
	for _, tt := range tests {
		r := env.do(t, ada, http.MethodPut, tt.path, tt.body)
		if r.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: status = %d %s, want 422", tt.name, r.status, r.body)
		}
	}

	wantStatus(t, env.do(t, ada, http.MethodPatch, "/api/projects/TRAX", `{"defaultRole":"maintainer"}`), http.StatusUnprocessableEntity)

	// Keys never change who may do what, even with projects:write.
	bearer := []string{"Authorization", "Bearer " + key.Token}

	wantError(t, env.do(t, newClient(t), http.MethodPatch, "/api/projects/TRAX", `{"defaultRole":"none"}`, bearer...),
		http.StatusForbidden, "session_required")
	wantError(t, env.do(t, newClient(t), http.MethodPut, "/api/projects/TRAX/members/"+env.me(t, ada), `{"role":"viewer"}`, bearer...),
		http.StatusForbidden, "session_required")
}
