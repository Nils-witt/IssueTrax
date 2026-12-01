package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

type storageRoleJSON struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DefaultRole string `json:"defaultRole"`
	Role        string `json:"role"`
}

func (e *testEnv) storageAs(t *testing.T, c *http.Client, id string, header ...string) storageRoleJSON {
	t.Helper()

	r := e.do(t, c, http.MethodGet, "/api/storages/"+id, "", header...)
	wantStatus(t, r, http.StatusOK)

	var s storageRoleJSON
	r.json(t, &s)

	return s
}

func (e *testEnv) rootStorageNames(t *testing.T, c *http.Client, header ...string) string {
	t.Helper()

	r := e.do(t, c, http.MethodGet, "/api/storages", "", header...)
	wantStatus(t, r, http.StatusOK)

	var page struct {
		Items []storageRoleJSON `json:"items"`
	}
	r.json(t, &page)

	names := make([]string, 0, len(page.Items))
	for _, s := range page.Items {
		names = append(names, s.Name+":"+s.Role)
	}

	return strings.Join(names, " ")
}

func TestStorageMembers_Roles(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	ada, adaID := env.loginAs(t, "ada")
	bob, bobID := env.loginAs(t, "bob")

	warehouse := env.createStorage(t, ada, `{"name":"Warehouse","defaultRole":"none"}`)
	room := env.createStorage(t, ada, `{"name":"Room","parentId":"`+warehouse.ID+`"}`)
	env.createStorage(t, ada, `{"name":"Lab"}`)

	if s := env.storageAs(t, ada, room.ID); s.Role != "maintainer" || s.DefaultRole != "none" {
		t.Fatalf("creator sees %+v, want inherited maintainer of an inheriting room", s)
	}

	// Bob neither sees the closed warehouse nor what is in it.
	if got := env.rootStorageNames(t, bob); got != "Lab:editor" {
		t.Fatalf("bob's roots = %q, want only the lab", got)
	}

	wantError(t, env.do(t, bob, http.MethodGet, "/api/storages/"+room.ID, ""), http.StatusNotFound, "storage_not_found")

	r := env.do(t, ada, http.MethodPut, "/api/storages/"+room.ID+"/members/"+bobID, `{"role":"viewer"}`)
	wantStatus(t, r, http.StatusOK)

	var m memberJSON
	if r.json(t, &m); m.Role != "viewer" || m.User.ID != bobID {
		t.Fatalf("PUT member = %+v", m)
	}

	if got := env.rootStorageNames(t, bob); got != "Lab:editor Room:viewer" {
		t.Fatalf("bob's roots = %q, want the lab and the room", got)
	}

	// Viewers may not add storages or manage members.
	wantError(t, env.do(t, bob, http.MethodPost, "/api/storages", `{"name":"Box","parentId":"`+room.ID+`"}`),
		http.StatusForbidden, "storage_role_required")
	wantError(t, env.do(t, bob, http.MethodPut, "/api/storages/"+room.ID+"/members/"+bobID, `{"role":"maintainer"}`),
		http.StatusForbidden, "storage_role_required")

	r = env.do(t, bob, http.MethodGet, "/api/storages/"+room.ID+"/members", "")
	wantStatus(t, r, http.StatusOK)

	var members []memberJSON
	if r.json(t, &members); len(members) != 1 || members[0].User.ID != bobID {
		t.Fatalf("room members = %+v, want only bob (ada is inherited)", members)
	}

	wantError(t, env.do(t, ada, http.MethodPut, "/api/storages/"+room.ID+"/members/"+adaID, `{"role":"owner"}`),
		http.StatusUnprocessableEntity, "validation_failed")

	wantStatus(t, env.do(t, ada, http.MethodDelete, "/api/storages/"+room.ID+"/members/"+bobID, ""), http.StatusNoContent)
	wantStatus(t, env.do(t, bob, http.MethodGet, "/api/storages/"+room.ID, ""), http.StatusNotFound)
}

func TestStorageMembers_GrantedStorages(t *testing.T) {
	t.Parallel()

	env, c := signedIn(t)
	warehouse := env.createStorage(t, c, `{"name":"Warehouse"}`)
	room := env.createStorage(t, c, `{"name":"Room","parentId":"`+warehouse.ID+`"}`)
	lab := env.createStorage(t, c, `{"name":"Lab"}`)

	r := env.do(t, c, http.MethodPost, "/api/service-accounts", `{"name":"inventory"}`)
	wantStatus(t, r, http.StatusCreated)

	var bot serviceAccountBody
	r.json(t, &bot)

	r = env.do(t, c, http.MethodPut, "/api/service-accounts/"+bot.ID+"/grant",
		`{"scopes":["storage:read"],"allStorages":false,"storages":["0190d2a4-7f3e-7c4b-9e3a-2b1c0d9e8f7a"]}`)
	wantError(t, r, http.StatusUnprocessableEntity, "validation_failed")

	if !strings.Contains(r.body, `"storages.0":"unknown"`) {
		t.Fatalf("unknown granted storage: %s", r.body)
	}

	_, key := env.newGrantedBot(t, c, "ci",
		`{"scopes":["storage:write"],"allStorages":false,"storages":["`+room.ID+`"]}`, "")
	anon := newClient(t)
	bearer := []string{"Authorization", "Bearer " + key.Token}

	if got := env.rootStorageNames(t, anon, bearer...); got != "Room:maintainer" {
		t.Fatalf("key's roots = %q, want only the granted room", got)
	}

	wantStatus(t, env.do(t, anon, http.MethodGet, "/api/storages/"+lab.ID, "", bearer...), http.StatusNotFound)
	wantStatus(t, env.do(t, anon, http.MethodPost, "/api/storages", `{"name":"Mine"}`, bearer...), http.StatusForbidden)
	wantStatus(t, env.do(t, anon, http.MethodPost, "/api/storages", `{"name":"Box","parentId":"`+room.ID+`"}`, bearer...),
		http.StatusCreated)

	me := env.do(t, anon, http.MethodGet, "/api/me", "", bearer...)
	wantStatus(t, me, http.StatusOK)

	if !strings.Contains(me.body, `"allStorages":false,"storages":["`+room.ID+`"]`) {
		t.Fatalf("GET /api/me = %s, want the granted storage", me.body)
	}
}

// A key may add storages where it may write, but only people choose who
// else may see them: a key limited to a closed storage must not open a new
// child of it to everyone.
func TestStorages_KeyCannotChooseDefaultRole(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	admin := env.adminClient(t)
	closed := env.createStorage(t, admin, `{"name":"Closed","defaultRole":"none"}`)
	eve, _ := env.loginAs(t, "eve")

	_, key := env.newGrantedBot(t, admin, "inventory",
		`{"scopes":["storage:write"],"allStorages":false,"storages":["`+closed.ID+`"]}`, "")
	bearer := []string{"Authorization", "Bearer " + key.Token}
	anon := newClient(t)

	r := env.do(t, anon, http.MethodPost, "/api/storages",
		`{"name":"Leak","parentId":"`+closed.ID+`","defaultRole":"editor"}`, bearer...)
	wantError(t, r, http.StatusForbidden, "session_required")

	r = env.do(t, anon, http.MethodPost, "/api/storages", `{"name":"Box","parentId":"`+closed.ID+`"}`, bearer...)
	wantStatus(t, r, http.StatusCreated)

	if !strings.Contains(r.body, `"defaultRole":"none"`) {
		t.Fatalf("key-created child = %s, want defaultRole none", r.body)
	}

	var box storageJSON
	r.json(t, &box)

	wantStatus(t, env.do(t, eve, http.MethodGet, "/api/storages/"+box.ID, ""), http.StatusNotFound)
}
