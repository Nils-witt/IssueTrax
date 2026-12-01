package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
	"nilswitt.dev/issuetrax/internal/core/service"
)

func (f *authFixture) addBot(t *testing.T, name string) domain.User {
	t.Helper()

	bot, err := f.accounts.Create(t.Context(), f.addUser(t, "creator-of-"+name), name)
	if err != nil {
		t.Fatalf("create service account %q: %v", name, err)
	}

	return bot.User
}

// grantBot replaces what the service account bot may do, as the admin actor.
func (f *authFixture) grantBot(t *testing.T, actor, bot domain.User, grant domain.Grant) {
	t.Helper()

	if _, err := f.accounts.SetGrant(t.Context(), actor, domain.FullGrant(), bot.ID, grant); err != nil {
		t.Fatalf("grant %s: %v", bot.DisplayName, err)
	}
}

func mustGrant(t *testing.T, allScopes bool, scopes []string, allProjects bool, projects []string) domain.Grant {
	t.Helper()

	g, err := domain.NewGrant(domain.GrantParams{
		AllScopes: allScopes, Scopes: scopes, AllProjects: allProjects, Projects: projects, AllStorages: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	return g
}

func TestBotService_Create(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	ada := f.addAdmin(t, "ada")

	created, err := f.accounts.Create(t.Context(), ada, "Bot-CI")
	if err != nil {
		t.Fatal(err)
	}

	bot := created.User

	if !created.Grant.Equal(domain.Grant{}) {
		t.Fatalf("new account grant = %+v, want nothing", created.Grant)
	}

	if bot.DisplayName != "bot-ci" || !bot.IsServiceAccount() || !bot.CreatedAt.Equal(testNow) {
		t.Fatalf("Create() = %+v", bot)
	}

	_, err = f.accounts.Create(t.Context(), ada, "ci")
	wantCode(t, err, domain.CodeServiceAccountNameTaken)

	_, err = f.accounts.Create(t.Context(), ada, "no spaces")
	wantField(t, err, "name", domain.FieldInvalid)

	_, err = f.accounts.Create(t.Context(), bot, "sneaky")
	wantCode(t, err, domain.CodeSessionRequired)

	f.addBot(t, "alpha")

	list, err := f.accounts.List(t.Context())
	if err != nil || len(list) != 2 || list[0].User.DisplayName != "bot-alpha" || list[1].User.ID != bot.ID {
		t.Fatalf("List() = %+v, %v; want [bot-alpha bot-ci]", list, err)
	}
}

func TestBotService_CreateKey(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	ada := f.addAdmin(t, "ada")
	bot := f.addBot(t, "ci")
	exp := testNow.Add(24 * time.Hour)

	key, token, err := f.accounts.CreateKey(t.Context(), ada, bot.ID, " deploy ", &exp, domain.FullGrant())
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(token, "itx_") || !strings.HasPrefix(token, key.Prefix) || len(key.Prefix) != 12 ||
		key.Name != "deploy" || key.CreatedBy != ada.ID || key.UserID != bot.ID || !key.ExpiresAt.Equal(exp) {
		t.Fatalf("CreateKey() = %+v, %q", key, token)
	}

	_, _, err = f.accounts.CreateKey(t.Context(), bot, bot.ID, "self", nil, domain.FullGrant())
	wantCode(t, err, domain.CodeSessionRequired)

	_, _, err = f.accounts.CreateKey(t.Context(), ada, ada.ID, "person", nil, domain.FullGrant())
	wantCode(t, err, domain.CodeServiceAccountNotFound)

	_, _, err = f.accounts.CreateKey(t.Context(), ada, bot.ID, "", nil, domain.FullGrant())
	wantField(t, err, "name", domain.FieldRequired)

	keys, err := f.accounts.ListKeys(t.Context(), bot.ID)
	if err != nil || len(keys) != 1 || keys[0].ID != key.ID {
		t.Fatalf("ListKeys() = %+v, %v", keys, err)
	}

	_, err = f.accounts.ListKeys(t.Context(), domain.UserID(uuid.New()))
	wantCode(t, err, domain.CodeServiceAccountNotFound)
}

func TestBotService_RevokeKey(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	ada := f.addAdmin(t, "ada")
	bot, other := f.addBot(t, "ci"), f.addBot(t, "other")

	key, _, err := f.accounts.CreateKey(t.Context(), ada, bot.ID, "deploy", nil, domain.FullGrant())
	if err != nil {
		t.Fatal(err)
	}

	_, err = f.accounts.RevokeKey(t.Context(), ada, other.ID, key.ID)
	wantCode(t, err, domain.CodeAPIKeyNotFound)

	_, err = f.accounts.RevokeKey(t.Context(), bot, bot.ID, key.ID)
	wantCode(t, err, domain.CodeSessionRequired)

	revoked, err := f.accounts.RevokeKey(t.Context(), ada, bot.ID, key.ID)
	if err != nil || revoked.RevokedAt == nil || !revoked.RevokedAt.Equal(testNow) {
		t.Fatalf("RevokeKey() = %+v, %v", revoked, err)
	}

	if _, err := f.accounts.RevokeKey(t.Context(), ada, bot.ID, key.ID); err != nil {
		t.Fatalf("second RevokeKey() = %v", err)
	}
}

func TestAuthService_AuthenticateAPIKey(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	ada := f.addAdmin(t, "ada")
	bot := f.addBot(t, "ci")
	exp := testNow.Add(time.Hour)

	key, token, err := f.accounts.CreateKey(t.Context(), ada, bot.ID, "deploy", &exp, domain.FullGrant())
	if err != nil {
		t.Fatal(err)
	}

	got, grant, err := f.auth.AuthenticateAPIKey(t.Context(), token)
	if err != nil || got.ID != bot.ID || !grant.Equal(domain.Grant{}) {
		t.Fatalf("AuthenticateAPIKey() = %+v, %+v, %v; want bot without grant", got, grant, err)
	}

	stored, _ := f.repos.APIKeys.Get(t.Context(), key.ID)
	if stored.LastUsedAt == nil || !stored.LastUsedAt.Equal(testNow) {
		t.Fatalf("LastUsedAt = %v, want %v", stored.LastUsedAt, testNow)
	}

	for _, bad := range []string{"", "itx_unknown", strings.TrimPrefix(token, "itx_"), token + "x"} {
		_, _, err := f.auth.AuthenticateAPIKey(t.Context(), bad)
		wantCode(t, err, domain.CodeInvalidAPIKey)
	}

	*f.clock = exp
	_, _, err = f.auth.AuthenticateAPIKey(t.Context(), token)
	wantCode(t, err, domain.CodeInvalidAPIKey)

	*f.clock = testNow
	if _, err := f.accounts.RevokeKey(t.Context(), ada, bot.ID, key.ID); err != nil {
		t.Fatal(err)
	}

	_, _, err = f.auth.AuthenticateAPIKey(t.Context(), token)
	wantCode(t, err, domain.CodeInvalidAPIKey)
}

func TestAuthService_AuthenticateAPIKey_RejectsPeople(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	ada := f.addAdmin(t, "ada")

	// A key can only be created for service accounts; plant one directly.
	token := "itx_" + strings.Repeat("a", 43)

	key, err := domain.NewAPIKey(domain.APIKeyID(uuid.New()), ada.ID, "planted", service.HashTokenForTest(token), "itx_aaaaaaaa", domain.FullGrant(), ada.ID, nil, testNow)
	if err != nil {
		t.Fatal(err)
	}

	if err := f.repos.APIKeys.Create(t.Context(), key); err != nil {
		t.Fatal(err)
	}

	_, _, err = f.auth.AuthenticateAPIKey(t.Context(), token)
	wantCode(t, err, domain.CodeInvalidAPIKey)
}

func TestBotService_SetGrant(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	ada := f.addAdmin(t, "ada")
	bot := f.addBot(t, "ci")
	f.addProject(t, "TRAX", "IssueTrax")

	grant := mustGrant(t, false, []string{"issues:write"}, false, []string{"trax"})

	got, err := f.accounts.SetGrant(t.Context(), ada, domain.FullGrant(), bot.ID, grant)
	if err != nil || got.User.ID != bot.ID || !got.Grant.Equal(grant) {
		t.Fatalf("SetGrant() = %+v, %v", got, err)
	}

	list, err := f.accounts.List(t.Context())
	if err != nil || len(list) != 1 || !list[0].Grant.Equal(grant) {
		t.Fatalf("List() = %+v, %v; want the new grant", list, err)
	}

	if want := []domain.Scope{domain.ScopeIssuesRead, domain.ScopeIssuesWrite}; !slices.Equal(list[0].Grant.Scopes, want) {
		t.Fatalf("scopes = %v, want %v (write implies read)", list[0].Grant.Scopes, want)
	}

	_, err = f.accounts.SetGrant(t.Context(), ada, domain.FullGrant(), bot.ID, mustGrant(t, true, nil, false, []string{"TRAX", "NOPE"}))
	wantField(t, err, "projects.0", domain.FieldUnknown)

	_, err = f.accounts.SetGrant(t.Context(), bot, domain.FullGrant(), bot.ID, domain.FullGrant())
	wantCode(t, err, domain.CodeSessionRequired)

	_, err = f.accounts.SetGrant(t.Context(), ada, domain.FullGrant(), ada.ID, domain.FullGrant())
	wantCode(t, err, domain.CodeServiceAccountNotFound)

	entries := f.auditLog(t)
	if entries[0].Action != domain.AuditServiceAccountGrant || entries[0].TargetID != bot.ID.String() {
		t.Fatalf("latest audit entry = %+v, want the grant", entries[0])
	}

	wantChange(t, entries[0], "grant", "- @ - storages: -", "issues:read issues:write @ TRAX")
}

func TestBotService_CreateKey_GrantWithinAccount(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	ada := f.addAdmin(t, "ada")
	bot := f.addBot(t, "ci")
	f.addProject(t, "TRAX", "IssueTrax")
	f.addProject(t, "OPS", "Operations")
	f.grantBot(t, ada, bot, mustGrant(t, false, []string{"issues:write", "storage:read"}, false, []string{"TRAX"}))

	narrow := mustGrant(t, false, []string{"issues:read"}, false, []string{"TRAX"})

	key, _, err := f.accounts.CreateKey(t.Context(), ada, bot.ID, "narrow", nil, narrow)
	if err != nil || !key.Grant.Equal(narrow) {
		t.Fatalf("CreateKey(narrow) = %+v, %v", key, err)
	}

	_, _, err = f.accounts.CreateKey(t.Context(), ada, bot.ID, "more scopes", nil, mustGrant(t, false, []string{"catalog:read"}, true, nil))
	wantField(t, err, "scopes", domain.FieldOutOfRange)

	_, _, err = f.accounts.CreateKey(t.Context(), ada, bot.ID, "more projects", nil, mustGrant(t, false, nil, false, []string{"OPS"}))
	wantField(t, err, "projects", domain.FieldOutOfRange)

	if _, _, err := f.accounts.CreateKey(t.Context(), ada, bot.ID, "inherit", nil, domain.FullGrant()); err != nil {
		t.Fatalf("CreateKey(full) = %v; an inheriting key is always within its account", err)
	}
}

func TestAuthService_AuthenticateAPIKey_EffectiveGrant(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	ada := f.addAdmin(t, "ada")
	bot := f.addBot(t, "ci")
	f.addProject(t, "TRAX", "IssueTrax")
	f.addProject(t, "OPS", "Operations")
	f.grantBot(t, ada, bot, mustGrant(t, false, []string{"issues:write", "storage:read"}, true, nil))

	_, token, err := f.accounts.CreateKey(t.Context(), ada, bot.ID, "deploy", nil,
		mustGrant(t, false, []string{"issues:read", "storage:read"}, false, []string{"OPS"}))
	if err != nil {
		t.Fatal(err)
	}

	_, grant, err := f.auth.AuthenticateAPIKey(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}

	want := mustGrant(t, false, []string{"issues:read", "storage:read"}, false, []string{"OPS"})
	if !grant.Equal(want) {
		t.Fatalf("grant = %+v, want %+v", grant, want)
	}

	// Narrowing the account narrows its keys too.
	f.grantBot(t, ada, bot, mustGrant(t, false, []string{"issues:read"}, false, []string{"TRAX"}))

	_, grant, err = f.auth.AuthenticateAPIKey(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}

	want = mustGrant(t, false, []string{"issues:read"}, false, nil)
	if !grant.Equal(want) {
		t.Fatalf("after narrowing, grant = %+v, want %+v", grant, want)
	}
}

func TestBotService_OnlyOwnerOrAdminManages(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	bob, eve, root := f.addUser(t, "bob"), f.addUser(t, "eve"), f.addAdmin(t, "root")
	f.addProject(t, "TRAX", "IssueTrax")

	created, err := f.accounts.Create(t.Context(), bob, "ci")
	if err != nil || created.Owner == nil || *created.Owner != bob.ID {
		t.Fatalf("Create() = %+v, %v; want owned by bob", created, err)
	}

	bot := created.User
	bobGrant := domain.PersonGrant(map[domain.ProjectKey]domain.ProjectRole{"TRAX": domain.ProjectRoleEditor}, nil)
	issues := mustGrant(t, false, []string{"issues:write"}, false, []string{"TRAX"})

	if _, err := f.accounts.SetGrant(t.Context(), bob, bobGrant, bot.ID, issues); err != nil {
		t.Fatalf("owner SetGrant() = %v", err)
	}

	key, _, err := f.accounts.CreateKey(t.Context(), bob, bot.ID, "deploy", nil, domain.FullGrant())
	if err != nil {
		t.Fatalf("owner CreateKey() = %v", err)
	}

	// Another person may neither widen, mint keys for nor revoke keys of
	// bob's account, even with the same roles.
	_, err = f.accounts.SetGrant(t.Context(), eve, bobGrant, bot.ID, issues)
	wantCode(t, err, domain.CodeServiceAccountOwner)

	_, _, err = f.accounts.CreateKey(t.Context(), eve, bot.ID, "stolen", nil, domain.FullGrant())
	wantCode(t, err, domain.CodeServiceAccountOwner)

	_, err = f.accounts.RevokeKey(t.Context(), eve, bot.ID, key.ID)
	wantCode(t, err, domain.CodeServiceAccountOwner)

	// A forged Admin flag on the actor does not count: the stored user does.
	forged := eve
	forged.Admin = true

	_, err = f.accounts.RevokeKey(t.Context(), forged, bot.ID, key.ID)
	wantCode(t, err, domain.CodeServiceAccountOwner)

	if _, err := f.accounts.RevokeKey(t.Context(), root, bot.ID, key.ID); err != nil {
		t.Fatalf("admin RevokeKey() = %v", err)
	}

	list, err := f.accounts.List(t.Context())
	if err != nil || len(list) != 1 || list[0].Owner == nil || *list[0].Owner != bob.ID {
		t.Fatalf("List() = %+v, %v; want the owner", list, err)
	}
}

// Accounts without a recorded owner (created before owners were kept) are
// managed by admins only.
func TestBotService_UnownedAccountsAreAdminOnly(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	bob, root := f.addUser(t, "bob"), f.addAdmin(t, "root")
	f.addProject(t, "TRAX", "IssueTrax")

	bobGrant := domain.PersonGrant(map[domain.ProjectKey]domain.ProjectRole{"TRAX": domain.ProjectRoleEditor}, nil)
	issues := mustGrant(t, false, []string{"issues:write"}, false, []string{"TRAX"})

	legacy, err := domain.NewServiceAccount(domain.UserID(uuid.New()), "legacy", testNow)
	if err != nil {
		t.Fatal(err)
	}

	if err := f.repos.Users.Create(t.Context(), legacy); err != nil {
		t.Fatal(err)
	}

	_, err = f.accounts.SetGrant(t.Context(), bob, bobGrant, legacy.ID, issues)
	wantCode(t, err, domain.CodeServiceAccountOwner)

	if _, err := f.accounts.SetGrant(t.Context(), root, domain.FullGrant(), legacy.ID, issues); err != nil {
		t.Fatalf("admin SetGrant(legacy) = %v", err)
	}
}

func TestBotService_SetGrant_LimitedToActor(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	bob := f.addUser(t, "bob")
	f.addProject(t, "TRAX", "IssueTrax")
	f.addProject(t, "OPS", "Operations")
	open, closed := f.addStorage(t, nil, "Open"), f.addStorage(t, nil, "Closed")

	created, err := f.accounts.Create(t.Context(), bob, "ci")
	if err != nil {
		t.Fatal(err)
	}

	bot := created.User
	// bob edits TRAX and the storage Open; he has no role in OPS or Closed.
	bobGrant := domain.PersonGrant(
		map[domain.ProjectKey]domain.ProjectRole{"TRAX": domain.ProjectRoleEditor},
		map[domain.StorageID]domain.ProjectRole{open.ID: domain.ProjectRoleEditor},
	)

	storageGrant := func(scope string, ids ...domain.StorageID) domain.Grant {
		raw := make([]string, 0, len(ids))
		for _, id := range ids {
			raw = append(raw, id.String())
		}

		g, err := domain.NewGrant(domain.GrantParams{Scopes: []string{scope}, Storages: raw})
		if err != nil {
			t.Fatal(err)
		}

		return g
	}

	for _, ok := range []domain.Grant{
		mustGrant(t, false, []string{"issues:write"}, false, []string{"TRAX"}),
		storageGrant("storage:read", open.ID),
	} {
		if _, err := f.accounts.SetGrant(t.Context(), bob, bobGrant, bot.ID, ok); err != nil {
			t.Fatalf("SetGrant(%s) = %v, want allowed", ok, err)
		}
	}

	for _, tt := range []struct {
		grant domain.Grant
		field string
	}{
		{mustGrant(t, true, nil, true, nil), "projects"},
		{mustGrant(t, false, []string{"issues:read"}, false, []string{"OPS"}), "projects"},
		{mustGrant(t, false, []string{"projects:write"}, false, []string{"TRAX"}), "projects"},
		{storageGrant("storage:read", closed.ID), "storages"},
		{storageGrant("storage:write", open.ID), "storages"},
	} {
		_, err := f.accounts.SetGrant(t.Context(), bob, bobGrant, bot.ID, tt.grant)
		wantField(t, err, tt.field, domain.FieldOutOfRange)
	}
}

// revokeDuringGrantLookup runs revoke once, the first time the grants of an
// account are read: between an API key lookup and its usage write.
type revokeDuringGrantLookup struct {
	port.ServiceAccountGrantRepository

	revoke func()
}

func (r *revokeDuringGrantLookup) GetMany(ctx context.Context, accounts []domain.UserID) (map[domain.UserID]domain.Grant, error) {
	if revoke := r.revoke; revoke != nil {
		r.revoke = nil
		revoke()
	}

	return r.ServiceAccountGrantRepository.GetMany(ctx, accounts)
}

func TestAuthService_AuthenticateAPIKey_UseCannotUndoRevocation(t *testing.T) {
	t.Parallel()

	f := newAuthFixture(t)
	ada := f.addAdmin(t, "ada")
	bot := f.addBot(t, "ci")
	f.grantBot(t, ada, bot, domain.FullGrant())

	key, token, err := f.accounts.CreateKey(t.Context(), ada, bot.ID, "deploy", nil, domain.FullGrant())
	if err != nil {
		t.Fatal(err)
	}

	grants := &revokeDuringGrantLookup{ServiceAccountGrantRepository: f.repos.Grants}
	grants.revoke = func() {
		if _, err := f.accounts.RevokeKey(t.Context(), ada, bot.ID, key.ID); err != nil {
			t.Errorf("RevokeKey() = %v", err)
		}
	}

	repos := f.repos
	repos.Grants = grants
	auth := service.NewAuthService(repos, f.idp, service.WithClock(func() time.Time { return testNow }))

	// The key was read before the revocation; this request may still pass,
	// but its usage write must not clear the revocation.
	if _, _, err := auth.AuthenticateAPIKey(t.Context(), token); err != nil {
		t.Fatalf("in-flight AuthenticateAPIKey() = %v", err)
	}

	stored, err := f.repos.APIKeys.Get(t.Context(), key.ID)
	if err != nil || !stored.Revoked() {
		t.Fatalf("stored key = %+v, %v; want still revoked", stored, err)
	}

	_, _, err = f.auth.AuthenticateAPIKey(t.Context(), token)
	wantCode(t, err, domain.CodeInvalidAPIKey)
}
