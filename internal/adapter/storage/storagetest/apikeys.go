package storagetest

import (
	"bytes"
	"testing"
	"time"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/service"
)

func apiKey(t *testing.T, r *service.Repositories, owner, by domain.User, name string, createdAt time.Time, expiresAt *time.Time) domain.APIKey {
	t.Helper()

	k := domain.APIKey{
		ID: domain.APIKeyID(newID()), UserID: owner.ID, Name: name, TokenHash: []byte("hash-" + name),
		Prefix: "itx_" + name, CreatedBy: by.ID, CreatedAt: createdAt, ExpiresAt: expiresAt,
		Grant: domain.Grant{Scopes: []domain.Scope{domain.ScopeIssuesRead}, AllProjects: true},
	}
	must(t, r.APIKeys.Create(t.Context(), k))

	return k
}

func equalTimePtr(a, b *time.Time) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b))
}

func equalAPIKeys(a, b domain.APIKey) bool {
	return a.ID == b.ID && a.UserID == b.UserID && a.Name == b.Name && bytes.Equal(a.TokenHash, b.TokenHash) &&
		a.Prefix == b.Prefix && a.CreatedBy == b.CreatedBy && a.CreatedAt.Equal(b.CreatedAt) &&
		equalTimePtr(a.ExpiresAt, b.ExpiresAt) && equalTimePtr(a.LastUsedAt, b.LastUsedAt) && equalTimePtr(a.RevokedAt, b.RevokedAt) &&
		a.Grant.Equal(b.Grant)
}

func testAPIKeysLifecycle(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ctx := t.Context()
	ada := user(t, r, "ada")
	bot := serviceAccount(t, r, "ci")
	exp := now.Add(time.Hour)

	k := apiKey(t, &r, bot, ada, "deploy", now, &exp)

	got, err := r.APIKeys.Get(ctx, k.ID)
	if err != nil || !equalAPIKeys(got, k) {
		t.Fatalf("Get() = %+v, %v; want %+v", got, err, k)
	}

	got, err = r.APIKeys.GetByHash(ctx, k.TokenHash)
	if err != nil || !equalAPIKeys(got, k) {
		t.Fatalf("GetByHash() = %+v, %v; want %+v", got, err, k)
	}

	_, err = r.APIKeys.Get(ctx, domain.APIKeyID(newID()))
	wantErr(t, err, domain.ErrAPIKeyNotFound)

	_, err = r.APIKeys.GetByHash(ctx, []byte("unknown"))
	wantErr(t, err, domain.ErrAPIKeyNotFound)

	used := now.Add(time.Minute)
	must(t, r.APIKeys.TouchLastUsed(ctx, k.ID, used))

	k.LastUsedAt = &used

	got, err = r.APIKeys.Get(ctx, k.ID)
	if err != nil || !equalAPIKeys(got, k) {
		t.Fatalf("after TouchLastUsed() = %+v, %v; want %+v", got, err, k)
	}

	revoked := now.Add(2 * time.Minute)

	at, err := r.APIKeys.Revoke(ctx, k.ID, revoked)
	if err != nil || !at.Equal(revoked) {
		t.Fatalf("Revoke() = %v, %v; want %v", at, err, revoked)
	}

	k.RevokedAt = &revoked

	// Revocation is final: revoking again keeps the first time, and a
	// later use is not recorded and cannot clear it.
	at, err = r.APIKeys.Revoke(ctx, k.ID, now.Add(3*time.Minute))
	if err != nil || !at.Equal(revoked) {
		t.Fatalf("second Revoke() = %v, %v; want the first time %v", at, err, revoked)
	}

	must(t, r.APIKeys.TouchLastUsed(ctx, k.ID, now.Add(4*time.Minute)))

	got, err = r.APIKeys.Get(ctx, k.ID)
	if err != nil || !equalAPIKeys(got, k) {
		t.Fatalf("after revoking = %+v, %v; want %+v", got, err, k)
	}

	unknown := domain.APIKeyID(newID())
	_, err = r.APIKeys.Revoke(ctx, unknown, revoked)
	wantErr(t, err, domain.ErrAPIKeyNotFound)
	must(t, r.APIKeys.TouchLastUsed(ctx, unknown, used))
}

func testAPIKeysListByUser(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ada := user(t, r, "ada")
	ci, ops := serviceAccount(t, r, "ci"), serviceAccount(t, r, "ops")

	older := apiKey(t, &r, ci, ada, "older", now, nil)
	newer := apiKey(t, &r, ci, ada, "newer", now.Add(time.Hour), nil)
	apiKey(t, &r, ops, ada, "other", now, nil)

	list, err := r.APIKeys.ListByUser(t.Context(), ci.ID)
	must(t, err)

	if len(list) != 2 || !equalAPIKeys(list[0], newer) || !equalAPIKeys(list[1], older) {
		t.Fatalf("ListByUser() = %+v, want [newer older]", list)
	}

	list, err = r.APIKeys.ListByUser(t.Context(), ada.ID)
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("ListByUser(no keys) = %#v, %v; want empty", list, err)
	}
}

func testGrantsGetAndPut(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ctx := t.Context()
	ci, ops := serviceAccount(t, r, "ci"), serviceAccount(t, r, "ops")

	got, err := r.Grants.GetMany(ctx, []domain.UserID{ci.ID, ops.ID})
	must(t, err)

	if len(got) != 2 || !got[ci.ID].Equal(domain.Grant{}) || !got[ops.ID].Equal(domain.Grant{}) {
		t.Fatalf("GetMany(never granted) = %+v, want zero grants", got)
	}

	narrow := domain.Grant{
		Scopes:   []domain.Scope{domain.ScopeIssuesRead, domain.ScopeIssuesWrite},
		Projects: []domain.ProjectKey{"OPS", "TRAX"},
		Storages: []domain.StorageID{domain.StorageID(newID())},
	}
	must(t, r.Grants.Put(ctx, ci.ID, narrow))
	must(t, r.Grants.Put(ctx, ops.ID, narrow))
	must(t, r.Grants.Put(ctx, ops.ID, domain.FullGrant()))

	got, err = r.Grants.GetMany(ctx, []domain.UserID{ci.ID, ops.ID})
	must(t, err)

	if !got[ci.ID].Equal(narrow) || !got[ops.ID].Equal(domain.FullGrant()) {
		t.Fatalf("GetMany() = %+v, want ci narrow and ops replaced by full", got)
	}

	none, err := r.Grants.GetMany(ctx, nil)
	if err != nil || len(none) != 0 {
		t.Fatalf("GetMany(nil) = %+v, %v", none, err)
	}
}

func testOwnersGetAndPut(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ctx := t.Context()
	ada, bob := user(t, r, "ada"), user(t, r, "bob")
	ci, ops := serviceAccount(t, r, "ci"), serviceAccount(t, r, "ops")

	got, err := r.Owners.GetMany(ctx, []domain.UserID{ci.ID, ops.ID})
	if err != nil || len(got) != 0 {
		t.Fatalf("GetMany(no owners) = %+v, %v; want empty", got, err)
	}

	must(t, r.Owners.Put(ctx, ci.ID, ada.ID))
	must(t, r.Owners.Put(ctx, ops.ID, ada.ID))
	must(t, r.Owners.Put(ctx, ops.ID, bob.ID))

	got, err = r.Owners.GetMany(ctx, []domain.UserID{ci.ID, ops.ID, ada.ID})
	must(t, err)

	if len(got) != 2 || got[ci.ID] != ada.ID || got[ops.ID] != bob.ID {
		t.Fatalf("GetMany() = %+v, want ci owned by ada and ops by bob", got)
	}

	wantErr(t, r.Owners.Put(ctx, domain.UserID(newID()), ada.ID), domain.ErrUserNotFound)
	wantErr(t, r.Owners.Put(ctx, ci.ID, domain.UserID(newID())), domain.ErrUserNotFound)

	none, err := r.Owners.GetMany(ctx, nil)
	if err != nil || len(none) != 0 {
		t.Fatalf("GetMany(nil) = %+v, %v", none, err)
	}
}
