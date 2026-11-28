package storagetest

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

func pushSubscription(owner domain.User, endpoint string, at time.Time, key byte) domain.PushSubscription {
	return domain.PushSubscription{
		ID: domain.PushSubscriptionID(newID()), UserID: owner.ID, Endpoint: endpoint,
		P256dh: bytes.Repeat([]byte{key}, 65), Auth: bytes.Repeat([]byte{key}, 16), CreatedAt: at,
	}
}

func equalPushSubscriptions(a, b domain.PushSubscription) bool {
	return a.ID == b.ID && a.UserID == b.UserID && a.Endpoint == b.Endpoint && bytes.Equal(a.P256dh, b.P256dh) &&
		bytes.Equal(a.Auth, b.Auth) && a.CreatedAt.Equal(b.CreatedAt)
}

func endpoints(subs []domain.PushSubscription) []string {
	out := make([]string, 0, len(subs))
	for _, s := range subs {
		out = append(out, s.Endpoint)
	}

	return out
}

func testPushSubscriptionsList(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ctx := t.Context()
	ada, bob, eve := user(t, r, "ada"), user(t, r, "bob"), user(t, r, "eve")

	phone := pushSubscription(ada, "https://push.example/phone", now, 1)
	laptop := pushSubscription(ada, "https://push.example/laptop", now.Add(time.Minute), 2)
	tablet := pushSubscription(bob, "https://push.example/tablet", now.Add(2*time.Minute), 3)

	for _, s := range []domain.PushSubscription{laptop, phone, tablet} {
		must(t, r.PushSubscriptions.Save(ctx, s))
	}

	got, err := r.PushSubscriptions.ListByUsers(ctx, []domain.UserID{ada.ID})
	if err != nil || len(got) != 2 || !equalPushSubscriptions(got[0], phone) || !equalPushSubscriptions(got[1], laptop) {
		t.Fatalf("ListByUsers(ada) = %+v, %v", got, err)
	}

	got, err = r.PushSubscriptions.ListByUsers(ctx, []domain.UserID{ada.ID, bob.ID, eve.ID})
	if err != nil || !slices.Equal(endpoints(got), []string{phone.Endpoint, laptop.Endpoint, tablet.Endpoint}) {
		t.Fatalf("ListByUsers(all) = %v, %v", endpoints(got), err)
	}

	if got, err := r.PushSubscriptions.ListByUsers(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("ListByUsers(nil) = %+v, %v", got, err)
	}
}

func testPushSubscriptionsTakeOverAndDelete(t *testing.T, newRepos NewRepositories) {
	t.Helper()

	r := newRepos(t)
	ctx := t.Context()
	ada, bob, eve := user(t, r, "ada"), user(t, r, "bob"), user(t, r, "eve")

	phone := pushSubscription(ada, "https://push.example/phone", now, 1)
	laptop := pushSubscription(ada, "https://push.example/laptop", now.Add(time.Minute), 2)
	tablet := pushSubscription(bob, "https://push.example/tablet", now.Add(2*time.Minute), 3)

	for _, s := range []domain.PushSubscription{laptop, phone, tablet} {
		must(t, r.PushSubscriptions.Save(ctx, s))
	}

	// eve signs in on ada's phone: the subscription moves to her, keeping its ID.
	taken := pushSubscription(eve, phone.Endpoint, now.Add(time.Hour), 9)
	must(t, r.PushSubscriptions.Save(ctx, taken))

	taken.ID = phone.ID

	got, err := r.PushSubscriptions.ListByUsers(ctx, []domain.UserID{eve.ID})
	if err != nil || len(got) != 1 || !equalPushSubscriptions(got[0], taken) {
		t.Fatalf("after take over ListByUsers(eve) = %+v, %v; want %+v", got, err, taken)
	}

	if got, _ := r.PushSubscriptions.ListByUsers(ctx, []domain.UserID{ada.ID}); !slices.Equal(endpoints(got), []string{laptop.Endpoint}) {
		t.Fatalf("after take over ListByUsers(ada) = %v", endpoints(got))
	}

	// Only the owner's endpoint is deleted; unknown ones are ignored.
	must(t, r.PushSubscriptions.DeleteByEndpoint(ctx, ada.ID, tablet.Endpoint))
	must(t, r.PushSubscriptions.DeleteByEndpoint(ctx, bob.ID, tablet.Endpoint))
	must(t, r.PushSubscriptions.DeleteByEndpoint(ctx, bob.ID, tablet.Endpoint))
	must(t, r.PushSubscriptions.Delete(ctx, laptop.ID))
	must(t, r.PushSubscriptions.Delete(ctx, laptop.ID))

	got, err = r.PushSubscriptions.ListByUsers(ctx, []domain.UserID{ada.ID, bob.ID, eve.ID})
	if err != nil || !slices.Equal(endpoints(got), []string{phone.Endpoint}) {
		t.Fatalf("after deletes = %v, %v", endpoints(got), err)
	}
}
