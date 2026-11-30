package service_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
	"nilswitt.dev/issuetrax/internal/core/service"
)

// A browser's keys from RFC 8291.
var (
	testP256dh, _ = base64.RawURLEncoding.DecodeString("BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")
	testAuth, _   = base64.RawURLEncoding.DecodeString("BTBZMqHH6r4Tts7J_aSIgg")
)

// fakeSender records what it sends; endpoints in gone answer
// port.ErrPushSubscriptionGone and endpoints in failing a plain error.
type fakeSender struct {
	mu      sync.Mutex
	sent    map[string][]byte
	gone    []string
	failing []string
}

func (s *fakeSender) PublicKey() string { return "vapid-public" }

func (s *fakeSender) Send(_ context.Context, sub domain.PushSubscription, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case slices.Contains(s.gone, sub.Endpoint):
		return port.ErrPushSubscriptionGone
	case slices.Contains(s.failing, sub.Endpoint):
		return errors.New("push service down")
	}

	if s.sent == nil {
		s.sent = map[string][]byte{}
	}

	s.sent[sub.Endpoint] = payload

	return nil
}

func endpoint(name string) string { return "https://fcm.googleapis.com/fcm/send/" + name }

func subscribe(t *testing.T, push *service.PushService, user domain.UserID, name string) {
	t.Helper()

	err := push.Subscribe(t.Context(), user, port.SubscribePushInput{Endpoint: endpoint(name), P256dh: testP256dh, Auth: testAuth})
	if err != nil {
		t.Fatalf("Subscribe(%s) = %v", name, err)
	}
}

func TestPushService_Disabled(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	push := service.NewPushService(f.repos, nil)

	if s := push.Settings(); s.Enabled || s.PublicKey != "" {
		t.Fatalf("Settings() = %+v, want disabled", s)
	}

	err := push.Subscribe(t.Context(), testActor, port.SubscribePushInput{Endpoint: endpoint("a"), P256dh: testP256dh, Auth: testAuth})
	wantCode(t, err, domain.CodePushDisabled)

	if err := push.Deliver(t.Context(), domain.IssueNotification{Recipients: []domain.UserID{testActor}}); err != nil {
		t.Fatalf("Deliver() = %v", err)
	}
}

func TestPushService_Subscribe(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	push := service.NewPushService(f.repos, &fakeSender{})
	ada, bob := f.addUser(t, "ada"), f.addUser(t, "bob")

	if s := push.Settings(); !s.Enabled || s.PublicKey != "vapid-public" {
		t.Fatalf("Settings() = %+v", s)
	}

	err := push.Subscribe(t.Context(), ada.ID, port.SubscribePushInput{Endpoint: "https://evil.example/x", P256dh: testP256dh, Auth: testAuth})
	wantField(t, err, "endpoint", domain.FieldInvalid)

	err = push.Subscribe(t.Context(), ada.ID, port.SubscribePushInput{Endpoint: endpoint("a"), P256dh: testP256dh, Auth: testAuth[:8]})
	wantField(t, err, "keys.auth", domain.FieldInvalid)

	// The same browser subscribing for bob takes the subscription over.
	subscribe(t, push, ada.ID, "a")
	subscribe(t, push, bob.ID, "a")

	subs, err := f.repos.PushSubscriptions.ListByUsers(t.Context(), []domain.UserID{ada.ID, bob.ID})
	if err != nil || len(subs) != 1 || subs[0].UserID != bob.ID {
		t.Fatalf("subscriptions = %+v, %v", subs, err)
	}

	// Only the owner can unsubscribe.
	if err := push.Unsubscribe(t.Context(), ada.ID, endpoint("a")); err != nil {
		t.Fatal(err)
	}

	if subs, _ := f.repos.PushSubscriptions.ListByUsers(t.Context(), []domain.UserID{bob.ID}); len(subs) != 1 {
		t.Fatalf("after foreign Unsubscribe() = %+v", subs)
	}

	if err := push.Unsubscribe(t.Context(), bob.ID, endpoint("a")); err != nil {
		t.Fatal(err)
	}

	if subs, _ := f.repos.PushSubscriptions.ListByUsers(t.Context(), []domain.UserID{bob.ID}); len(subs) != 0 {
		t.Fatalf("after Unsubscribe() = %+v", subs)
	}
}

func TestPushService_Deliver(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	sender := &fakeSender{gone: []string{endpoint("old")}, failing: []string{endpoint("down")}}
	push := service.NewPushService(f.repos, sender)
	ada, bob, eve := f.addUser(t, "ada"), f.addUser(t, "bob"), f.addUser(t, "eve")
	f.addProject(t, "TRAX", "IssueTrax")

	subscribe(t, push, bob.ID, "phone")
	subscribe(t, push, bob.ID, "old")
	subscribe(t, push, bob.ID, "down")
	subscribe(t, push, eve.ID, "laptop")

	err := push.Deliver(t.Context(), domain.IssueNotification{
		Kind: domain.NotifyComment, Actor: ada.ID, Recipients: []domain.UserID{bob.ID},
		Project: "TRAX", Issue: 7, Title: "Login bug", Excerpt: "Looks fixed",
	})
	if err == nil || !strings.Contains(err.Error(), "push service down") {
		t.Fatalf("Deliver() = %v, want the failing subscription's error", err)
	}

	var got map[string]string
	if err := json.Unmarshal(sender.sent[endpoint("phone")], &got); err != nil {
		t.Fatalf("payload %q: %v", sender.sent[endpoint("phone")], err)
	}

	want := map[string]string{
		"kind": "comment", "key": "TRAX-7", "title": "Login bug", "actor": "ada", "excerpt": "Looks fixed", "url": "/p/TRAX/issues/7",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("payload = %v, want %v", got, want)
	}

	if _, ok := sender.sent[endpoint("laptop")]; ok {
		t.Fatal("eve was notified without being a recipient")
	}

	subs, _ := f.repos.PushSubscriptions.ListByUsers(t.Context(), []domain.UserID{bob.ID})
	if len(subs) != 2 || slices.ContainsFunc(subs, func(s domain.PushSubscription) bool { return s.Endpoint == endpoint("old") }) {
		t.Fatalf("subscriptions after Deliver() = %+v, want the gone one removed", subs)
	}
}

func TestPushService_DeliverOnlyToPeopleWithAccess(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	sender := &fakeSender{}
	push := service.NewPushService(f.repos, sender)
	ada, bob, eve := f.addUser(t, "ada"), f.addUser(t, "bob"), f.addUser(t, "eve")
	f.addProject(t, "SEC", "Secret")

	if _, err := f.projects.Update(t.Context(), f.tester(t), "SEC", port.UpdateProjectInput{DefaultRole: new("none")}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.projects.SetMember(t.Context(), f.tester(t), "SEC", bob.ID, "viewer"); err != nil {
		t.Fatal(err)
	}

	subscribe(t, push, bob.ID, "bob")
	subscribe(t, push, eve.ID, "eve")

	err := push.Deliver(t.Context(), domain.IssueNotification{
		Kind: domain.NotifyAssigned, Actor: ada.ID, Recipients: []domain.UserID{bob.ID, eve.ID}, Project: "SEC", Issue: 1, Title: "x",
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := sender.sent[endpoint("bob")]; !ok {
		t.Error("member bob was not notified")
	}

	if _, ok := sender.sent[endpoint("eve")]; ok {
		t.Error("eve was notified about a project they cannot see")
	}
}

// recipients summarizes notifications as "kind:name,name" in order.
func recipients(ns []domain.IssueNotification, names map[domain.UserID]string) []string {
	out := make([]string, 0, len(ns))

	for _, n := range ns {
		rs := make([]string, 0, len(n.Recipients))
		for _, id := range n.Recipients {
			rs = append(rs, names[id])
		}

		slices.Sort(rs)
		out = append(out, string(n.Kind)+":"+strings.Join(rs, ","))
	}

	return out
}

func TestIssueNotifications(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ada, bob, eve := f.addUser(t, "ada"), f.addUser(t, "bob"), f.addUser(t, "eve")
	names := map[domain.UserID]string{ada.ID: "ada", bob.ID: "bob", eve.ID: "eve"}

	f.addProject(t, "TRAX", "IssueTrax")
	f.notes.take()

	// ada creates an issue assigned to herself and bob: only bob hears.
	f.addIssue(t, ada.ID, "TRAX", port.CreateIssueInput{Title: "Login bug", Assignees: []domain.UserID{ada.ID, bob.ID}})

	if got := recipients(f.notes.take(), names); !slices.Equal(got, []string{"assigned:bob"}) {
		t.Fatalf("after create = %v", got)
	}

	// bob adds eve and closes it: eve is assigned, ada (creator) hears about the status.
	closed := domain.StatusClosed

	_, err := f.issues.Update(t.Context(), bob.ID, "TRAX", 1, port.UpdateIssueInput{
		Status: &closed, Assignees: &[]domain.UserID{ada.ID, bob.ID, eve.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	ns := f.notes.take()
	if got := recipients(ns, names); !slices.Equal(got, []string{"assigned:eve", "status:ada"}) {
		t.Fatalf("after update = %v", got)
	}

	if ns[1].Status != domain.StatusClosed || ns[1].Title != "Login bug" || ns[1].Project != "TRAX" || ns[1].Issue != 1 {
		t.Fatalf("status notification = %+v", ns[1])
	}

	// A change of the title alone tells nobody.
	title := "Login bug on Safari"
	if _, err := f.issues.Update(t.Context(), bob.ID, "TRAX", 1, port.UpdateIssueInput{Title: &title}); err != nil {
		t.Fatal(err)
	}

	if got := f.notes.take(); len(got) != 0 {
		t.Fatalf("after title change = %+v", got)
	}

	// A failed change tells nobody.
	unknown := []domain.UserID{domain.UserID(uuid.New())}
	if _, err := f.issues.Update(t.Context(), ada.ID, "TRAX", 1, port.UpdateIssueInput{Assignees: &unknown}); err == nil {
		t.Fatal("Update(unknown assignee) = nil error")
	}

	if got := f.notes.take(); len(got) != 0 {
		t.Fatalf("after failed update = %+v", got)
	}
}

func TestCommentNotifications(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ada, bob, eve := f.addUser(t, "ada"), f.addUser(t, "bob"), f.addUser(t, "eve")
	names := map[domain.UserID]string{ada.ID: "ada", bob.ID: "bob", eve.ID: "eve"}

	f.addProject(t, "TRAX", "IssueTrax")
	f.addIssue(t, ada.ID, "TRAX", port.CreateIssueInput{Title: "Login bug", Assignees: []domain.UserID{bob.ID, eve.ID}})
	f.notes.take()

	// eve comments: the creator and the other assignees hear.
	if _, err := f.comments.Create(t.Context(), eve.ID, "trax", 1, "  Works\n now  "); err != nil {
		t.Fatal(err)
	}

	ns := f.notes.take()
	if got := recipients(ns, names); !slices.Equal(got, []string{"comment:ada,bob"}) {
		t.Fatalf("after comment = %v", got)
	}

	if ns[0].Excerpt != "Works now" || ns[0].Project != "TRAX" || ns[0].Title != "Login bug" {
		t.Fatalf("comment notification = %+v", ns[0])
	}

	// Editing a comment tells nobody.
	comments, err := f.comments.List(t.Context(), "TRAX", 1)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.comments.Update(t.Context(), eve.ID, "TRAX", 1, comments[0].Comment.ID, "Works now!"); err != nil {
		t.Fatal(err)
	}

	if got := f.notes.take(); len(got) != 0 {
		t.Fatalf("after comment edit = %+v", got)
	}
}
