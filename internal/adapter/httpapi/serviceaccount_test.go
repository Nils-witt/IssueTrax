package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

type serviceAccountBody struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	DisplayName    string `json:"displayName"`
	ServiceAccount bool   `json:"serviceAccount"`
}

type apiKeyBody struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Token      string     `json:"token"`
	ExpiresAt  *time.Time `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
}

const fullGrant = `{"allScopes":true,"allProjects":true}`

// newBot uses the signed-in client c to create the service account name
// (owned by c's person), has an admin grant it everything and creates a key
// for it as c, and returns the account and the key with its token.
func (e *testEnv) newBot(t *testing.T, c *http.Client, name string) (serviceAccountBody, apiKeyBody) {
	t.Helper()

	return e.newGrantedBot(t, c, name, fullGrant, "")
}

// newGrantedBot is like newBot but grants the account accountGrant (as an
// admin, since people may only grant what they may do themselves) and the
// key keyGrant (JSON; empty for a key that inherits everything).
func (e *testEnv) newGrantedBot(t *testing.T, c *http.Client, name, accountGrant, keyGrant string) (serviceAccountBody, apiKeyBody) {
	t.Helper()

	r := e.do(t, c, http.MethodPost, "/api/service-accounts", `{"name":"`+name+`"}`)
	wantStatus(t, r, http.StatusCreated)

	var bot serviceAccountBody
	r.json(t, &bot)

	wantStatus(t, e.do(t, e.adminClient(t), http.MethodPut, "/api/service-accounts/"+bot.ID+"/grant", accountGrant), http.StatusOK)

	body := `{"name":"ci key"}`
	if keyGrant != "" {
		body = `{"name":"ci key","grant":` + keyGrant + `}`
	}

	r = e.do(t, c, http.MethodPost, "/api/service-accounts/"+bot.ID+"/keys", body)
	wantStatus(t, r, http.StatusCreated)

	if r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", r.header.Get("Cache-Control"))
	}

	var key apiKeyBody
	r.json(t, &key)

	return bot, key
}

// adminClient signs a new client in as the admin "root" without changing
// who later logins in the test sign in as.
func (e *testEnv) adminClient(t *testing.T) *http.Client {
	t.Helper()

	subject, groups := e.idp.subject, e.idp.groups
	e.idp.subject, e.idp.groups = "root", []string{testAdminGroup}

	c := newClient(t)
	e.login(t, c, "/")

	e.idp.subject, e.idp.groups = subject, groups

	return c
}

func TestServiceAccounts_Create(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	c := newClient(t)
	env.login(t, c, "/")

	bot, key := env.newBot(t, c, "CI")

	if bot.Name != "ci" || bot.DisplayName != "bot-ci" || !bot.ServiceAccount {
		t.Fatalf("created account = %+v", bot)
	}

	if !strings.HasPrefix(key.Token, "itx_") || !strings.HasPrefix(key.Token, key.Prefix) || key.Name != "ci key" {
		t.Fatalf("created key = %+v", key)
	}

	r := env.do(t, c, http.MethodPost, "/api/service-accounts", `{"name":"bot-ci"}`)
	wantStatus(t, r, http.StatusConflict)

	if r.errorCode(t) != "service_account_name_taken" {
		t.Fatalf("duplicate: %s", r.body)
	}

	r = env.do(t, c, http.MethodGet, "/api/service-accounts", "")
	wantStatus(t, r, http.StatusOK)

	var list []serviceAccountBody
	r.json(t, &list)

	if len(list) != 1 || list[0].ID != bot.ID {
		t.Fatalf("list = %s", r.body)
	}
}

func TestServiceAccounts_APIKeyAuth(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	c := newClient(t)
	env.login(t, c, "/")

	bot, key := env.newBot(t, c, "ci")

	// The bot authenticates with its key, without cookies.
	anon := newClient(t)
	bearer := []string{"Authorization", "Bearer " + key.Token}

	me := env.do(t, anon, http.MethodGet, "/api/me", "", bearer...)
	wantStatus(t, me, http.StatusOK)

	var meBody serviceAccountBody
	me.json(t, &meBody)

	if meBody.ID != bot.ID || !meBody.ServiceAccount {
		t.Fatalf("GET /api/me as bot = %s", me.body)
	}

	wantStatus(t, env.do(t, anon, http.MethodPost, "/api/projects", `{"key":"BOT","name":"Bot project"}`, bearer...), http.StatusCreated)
	wantStatus(t, env.do(t, anon, http.MethodPost, "/api/projects/BOT/issues", `{"title":"From CI"}`, bearer...), http.StatusCreated)

	env.wantBotCannotManage(t, anon, bot, key, bearer)

	r := env.do(t, c, http.MethodGet, "/api/service-accounts/"+bot.ID+"/keys", "")
	wantStatus(t, r, http.StatusOK)

	var keys []apiKeyBody
	r.json(t, &keys)

	if len(keys) != 1 || keys[0].Token != "" || keys[0].LastUsedAt == nil {
		t.Fatalf("keys = %s", r.body)
	}

	wantStatus(t, env.do(t, c, http.MethodDelete, "/api/service-accounts/"+bot.ID+"/keys/"+key.ID, ""), http.StatusNoContent)

	r = env.do(t, anon, http.MethodGet, "/api/me", "", bearer...)
	wantStatus(t, r, http.StatusUnauthorized)

	if r.errorCode(t) != "invalid_api_key" || !strings.HasPrefix(r.header.Get("WWW-Authenticate"), "Bearer") {
		t.Fatalf("revoked key: %d %v %s", r.status, r.header, r.body)
	}
}

// wantBotCannotManage checks that a service account cannot manage
// service accounts or keys, not even its own.
func (e *testEnv) wantBotCannotManage(t *testing.T, c *http.Client, bot serviceAccountBody, key apiKeyBody, bearer []string) {
	t.Helper()

	for _, req := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/service-accounts", ""},
		{http.MethodPost, "/api/service-accounts", `{"name":"evil"}`},
		{http.MethodPost, "/api/service-accounts/" + bot.ID + "/keys", `{"name":"more"}`},
		{http.MethodPut, "/api/service-accounts/" + bot.ID + "/grant", fullGrant},
		{http.MethodDelete, "/api/service-accounts/" + bot.ID + "/keys/" + key.ID, ""},
	} {
		r := e.do(t, c, req.method, req.path, req.body, bearer...)
		wantStatus(t, r, http.StatusForbidden)

		if r.errorCode(t) != "session_required" {
			t.Fatalf("%s %s as bot: %s", req.method, req.path, r.body)
		}
	}
}

func TestServiceAccounts_BadCredentials(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	c := newClient(t)
	env.login(t, c, "/")

	for _, header := range []string{"Bearer", "Bearer itx_nope", "Basic YWRhOmFkYQ==", "itx_nope"} {
		// Even with a valid session cookie, a bad Authorization header fails.
		r := env.do(t, c, http.MethodGet, "/api/me", "", "Authorization", header)
		wantStatus(t, r, http.StatusUnauthorized)

		if r.errorCode(t) != "invalid_api_key" {
			t.Fatalf("Authorization %q: %s", header, r.body)
		}
	}
}

func TestServiceAccounts_NotFound(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	c := newClient(t)
	env.login(t, c, "/")

	r := env.do(t, c, http.MethodGet, "/api/me", "")

	var me serviceAccountBody
	r.json(t, &me)

	for _, path := range []string{"/api/service-accounts/nope/keys", "/api/service-accounts/" + me.ID + "/keys"} {
		r := env.do(t, c, http.MethodGet, path, "")
		wantStatus(t, r, http.StatusNotFound)

		if r.errorCode(t) != "service_account_not_found" {
			t.Fatalf("GET %s: %s", path, r.body)
		}
	}

	bot, _ := env.newBot(t, c, "ci")
	r = env.do(t, c, http.MethodDelete, "/api/service-accounts/"+bot.ID+"/keys/nope", "")
	wantStatus(t, r, http.StatusNotFound)

	r = env.do(t, c, http.MethodPost, "/api/service-accounts/"+bot.ID+"/keys", `{"name":"x","expiresAt":"2000-01-01T00:00:00Z"}`)
	wantStatus(t, r, http.StatusUnprocessableEntity)
}

type grantBody struct {
	AllScopes   bool     `json:"allScopes"`
	Scopes      []string `json:"scopes"`
	AllProjects bool     `json:"allProjects"`
	Projects    []string `json:"projects"`
}

func TestServiceAccounts_Grant(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	c := newClient(t)
	env.login(t, c, "/")
	wantStatus(t, env.do(t, c, http.MethodPost, "/api/projects", `{"key":"TRAX","name":"IssueTrax"}`), http.StatusCreated)

	r := env.do(t, c, http.MethodPost, "/api/service-accounts", `{"name":"ci"}`)
	wantStatus(t, r, http.StatusCreated)

	var bot struct {
		serviceAccountBody

		Grant grantBody `json:"grant"`
	}
	r.json(t, &bot)

	if bot.Grant.AllScopes || bot.Grant.AllProjects || len(bot.Grant.Scopes) != 0 || bot.Grant.Scopes == nil {
		t.Fatalf("new account grant = %+v, want nothing", bot.Grant)
	}

	r = env.do(t, c, http.MethodPut, "/api/service-accounts/"+bot.ID+"/grant", `{"scopes":["issues:write"],"projects":["trax"]}`)
	wantStatus(t, r, http.StatusOK)
	r.json(t, &bot)

	if strings.Join(bot.Grant.Scopes, " ") != "issues:read issues:write" || strings.Join(bot.Grant.Projects, " ") != "TRAX" {
		t.Fatalf("granted = %+v", bot.Grant)
	}

	for body, field := range map[string]string{
		`{"scopes":["issues:delete"]}`: "scopes.0",
		`{"projects":["NOPE"]}`:        "projects.0",
	} {
		r = env.do(t, c, http.MethodPut, "/api/service-accounts/"+bot.ID+"/grant", body)
		wantStatus(t, r, http.StatusUnprocessableEntity)

		if !strings.Contains(r.body, `"`+field+`"`) {
			t.Fatalf("PUT grant %s: %s", body, r.body)
		}
	}

	r = env.do(t, c, http.MethodPost, "/api/service-accounts/"+bot.ID+"/keys", `{"name":"wide","grant":{"scopes":["storage:read"]}}`)
	wantStatus(t, r, http.StatusUnprocessableEntity)

	if !strings.Contains(r.body, `"scopes":"out_of_range"`) {
		t.Fatalf("key wider than account: %s", r.body)
	}
}

func TestServiceAccounts_ScopesAreEnforced(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	c := newClient(t)
	env.login(t, c, "/")

	for _, body := range []string{`{"key":"TRAX","name":"IssueTrax"}`, `{"key":"OPS","name":"Operations"}`} {
		wantStatus(t, env.do(t, c, http.MethodPost, "/api/projects", body), http.StatusCreated)
	}

	wantStatus(t, env.do(t, c, http.MethodPost, "/api/projects/OPS/issues", `{"title":"Secret"}`), http.StatusCreated)

	// The account may write issues anywhere; its key only reads TRAX.
	_, key := env.newGrantedBot(t, c, "ci",
		`{"scopes":["issues:write","projects:read"],"allProjects":true}`,
		`{"scopes":["issues:read","projects:read"],"projects":["TRAX"]}`)
	anon := newClient(t)
	bearer := []string{"Authorization", "Bearer " + key.Token}

	me := env.do(t, anon, http.MethodGet, "/api/me", "", bearer...)
	wantStatus(t, me, http.StatusOK)

	var meBody struct {
		Grant *grantBody `json:"grant"`
	}
	me.json(t, &meBody)

	if meBody.Grant == nil || strings.Join(meBody.Grant.Scopes, " ") != "issues:read projects:read" ||
		strings.Join(meBody.Grant.Projects, " ") != "TRAX" {
		t.Fatalf("GET /api/me grant = %s", me.body)
	}

	wantStatus(t, env.do(t, anon, http.MethodGet, "/api/projects/TRAX/issues", "", bearer...), http.StatusOK)

	r := env.do(t, anon, http.MethodPost, "/api/projects/TRAX/issues", `{"title":"Nope"}`, bearer...)
	wantStatus(t, r, http.StatusForbidden)

	if r.errorCode(t) != "insufficient_scope" ||
		r.header.Get("WWW-Authenticate") != `Bearer error="insufficient_scope", scope="issues:write"` {
		t.Fatalf("write without scope: %v %s", r.header, r.body)
	}

	for _, path := range []string{"/api/projects/OPS", "/api/projects/ops/issues", "/api/projects/OPS/issues/1"} {
		r = env.do(t, anon, http.MethodGet, path, "", bearer...)
		wantStatus(t, r, http.StatusNotFound)

		if r.errorCode(t) != "project_not_found" {
			t.Fatalf("GET %s outside the grant: %s", path, r.body)
		}
	}

	for _, path := range []string{"/api/storages", "/api/item-types", "/api/manufacturers", "/api/users"} {
		wantStatus(t, env.do(t, anon, http.MethodGet, path, "", bearer...), http.StatusForbidden)
	}

	r = env.do(t, anon, http.MethodGet, "/api/projects", "", bearer...)
	wantStatus(t, r, http.StatusOK)

	var projects struct {
		Items []struct {
			Key string `json:"key"`
		} `json:"items"`
		Total int `json:"total"`
	}
	r.json(t, &projects)

	if len(projects.Items) != 1 || projects.Items[0].Key != "TRAX" || projects.Total != 1 {
		t.Fatalf("GET /api/projects = %s, want only TRAX", r.body)
	}

	// People are never limited.
	wantStatus(t, env.do(t, c, http.MethodGet, "/api/projects/OPS/issues", ""), http.StatusOK)
}

func TestServiceAccounts_ProjectLimitedKeyCannotCreateProjects(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	c := newClient(t)
	env.login(t, c, "/")
	wantStatus(t, env.do(t, c, http.MethodPost, "/api/projects", `{"key":"TRAX","name":"IssueTrax"}`), http.StatusCreated)

	_, key := env.newGrantedBot(t, c, "ci", `{"allScopes":true,"projects":["TRAX"]}`, "")
	bearer := []string{"Authorization", "Bearer " + key.Token}

	r := env.do(t, newClient(t), http.MethodPost, "/api/projects", `{"key":"BOT","name":"Bot"}`, bearer...)
	wantStatus(t, r, http.StatusForbidden)

	if r.errorCode(t) != "insufficient_scope" {
		t.Fatalf("create project: %s", r.body)
	}
}

func TestServiceAccounts_UngrantedKeyCanOnlyIntrospect(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	c := newClient(t)
	env.login(t, c, "/")

	r := env.do(t, c, http.MethodPost, "/api/service-accounts", `{"name":"ci"}`)

	var bot serviceAccountBody
	r.json(t, &bot)

	r = env.do(t, c, http.MethodPost, "/api/service-accounts/"+bot.ID+"/keys", `{"name":"k"}`)
	wantStatus(t, r, http.StatusCreated)

	var key apiKeyBody
	r.json(t, &key)

	bearer := []string{"Authorization", "Bearer " + key.Token}
	anon := newClient(t)

	wantStatus(t, env.do(t, anon, http.MethodGet, "/api/me", "", bearer...), http.StatusOK)
	wantStatus(t, env.do(t, anon, http.MethodGet, "/api/projects", "", bearer...), http.StatusForbidden)
}

func TestServiceAccounts_PeopleGrantOnlyWhatTheyMay(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	ada, _ := env.loginAs(t, "ada")
	wantStatus(t, env.do(t, ada, http.MethodPost, "/api/projects", `{"key":"TRAX","name":"IssueTrax","defaultRole":"none"}`),
		http.StatusCreated)

	eve, eveID := env.loginAs(t, "eve")

	r := env.do(t, eve, http.MethodPost, "/api/service-accounts", `{"name":"evebot"}`)
	wantStatus(t, r, http.StatusCreated)

	var bot struct {
		serviceAccountBody

		OwnerID    *string `json:"ownerId"`
		Manageable bool    `json:"manageable"`
	}
	r.json(t, &bot)

	if bot.OwnerID == nil || *bot.OwnerID != eveID || !bot.Manageable {
		t.Fatalf("created account = %+v, want owned and manageable by eve", bot)
	}

	grant := "/api/service-accounts/" + bot.ID + "/grant"

	// eve has no role in TRAX and no admin rights: she cannot hand her
	// account access to it, nor to every project or storage.
	for _, body := range []string{
		`{"allScopes":true,"allProjects":true}`,
		`{"scopes":["issues:read"],"projects":["TRAX"]}`,
	} {
		r = env.do(t, eve, http.MethodPut, grant, body)
		wantError(t, r, http.StatusUnprocessableEntity, "validation_failed")

		if !strings.Contains(r.body, `"projects":"out_of_range"`) {
			t.Fatalf("PUT grant %s = %s, want projects out of range", body, r.body)
		}
	}

	wantStatus(t, env.do(t, eve, http.MethodPut, grant, `{"scopes":["catalog:read"]}`), http.StatusOK)

	r = env.do(t, eve, http.MethodPost, "/api/service-accounts/"+bot.ID+"/keys", `{"name":"k"}`)
	wantStatus(t, r, http.StatusCreated)

	var key apiKeyBody
	r.json(t, &key)

	// ada may not manage eve's account, even though she maintains TRAX.
	wantError(t, env.do(t, ada, http.MethodPut, grant, `{"scopes":["issues:read"],"projects":["TRAX"]}`),
		http.StatusForbidden, "service_account_owner_required")
	wantError(t, env.do(t, ada, http.MethodPost, "/api/service-accounts/"+bot.ID+"/keys", `{"name":"mine"}`),
		http.StatusForbidden, "service_account_owner_required")
	wantError(t, env.do(t, ada, http.MethodDelete, "/api/service-accounts/"+bot.ID+"/keys/"+key.ID, ""),
		http.StatusForbidden, "service_account_owner_required")

	r = env.do(t, ada, http.MethodGet, "/api/service-accounts", "")
	wantStatus(t, r, http.StatusOK)

	if !strings.Contains(r.body, `"ownerId":"`+eveID+`","manageable":false`) {
		t.Fatalf("GET /api/service-accounts as ada = %s, want eve's account not manageable", r.body)
	}

	// A maintainer may give their own account full access to their project.
	r = env.do(t, ada, http.MethodPost, "/api/service-accounts", `{"name":"adabot"}`)
	wantStatus(t, r, http.StatusCreated)

	var own serviceAccountBody
	r.json(t, &own)
	wantStatus(t, env.do(t, ada, http.MethodPut, "/api/service-accounts/"+own.ID+"/grant",
		`{"allScopes":true,"projects":["TRAX"],"allStorages":false}`), http.StatusOK)

	// The admin may manage every account.
	wantStatus(t, env.do(t, env.adminClient(t), http.MethodDelete, "/api/service-accounts/"+bot.ID+"/keys/"+key.ID, ""),
		http.StatusNoContent)
}
