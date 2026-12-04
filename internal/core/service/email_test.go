package service_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
	"nilswitt.dev/issuetrax/internal/core/service"
)

// fakeMailer records the mails it sends; addresses in failing fail.
type fakeMailer struct {
	mu      sync.Mutex
	sent    []port.Mail
	failing []string
}

func (m *fakeMailer) Send(_ context.Context, mail port.Mail) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if slices.Contains(m.failing, mail.To) {
		return errors.New("smtp down")
	}

	m.sent = append(m.sent, mail)

	return nil
}

func (m *fakeMailer) to() []string {
	out := make([]string, 0, len(m.sent))
	for _, mail := range m.sent {
		out = append(out, mail.To)
	}

	slices.Sort(out)

	return out
}

// addMailUser adds a user named name with address name@example.com.
func addMailUser(t *testing.T, f *fixture, name string) domain.User {
	t.Helper()

	u := f.addUser(t, name)
	u.Email = name + "@example.com"

	if err := f.repos.Users.Update(t.Context(), u); err != nil {
		t.Fatal(err)
	}

	return u
}

func TestEmailService_Settings(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ada := addMailUser(t, f, "ada")

	disabled := service.NewEmailService(f.repos, nil, service.EmailConfig{})

	s, err := disabled.Settings(t.Context(), ada.ID)
	if err != nil || s.Available || !s.Enabled {
		t.Fatalf("Settings() without sender = %+v, %v; want unavailable, enabled", s, err)
	}

	// The choice is kept while the server cannot send.
	if s, err := disabled.SetEnabled(t.Context(), ada.ID, false); err != nil || s.Enabled {
		t.Fatalf("SetEnabled(false) = %+v, %v", s, err)
	}

	email := service.NewEmailService(f.repos, &fakeMailer{}, service.EmailConfig{})

	if s, err := email.Settings(t.Context(), ada.ID); err != nil || !s.Available || s.Enabled {
		t.Fatalf("Settings() = %+v, %v; want available, disabled", s, err)
	}

	_, err = email.Settings(t.Context(), domain.UserID(uuid.New()))
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("Settings(unknown) = %v", err)
	}
}

func TestEmailService_Deliver(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	mailer := &fakeMailer{failing: []string{"cid@example.com"}}
	email := service.NewEmailService(f.repos, mailer, service.EmailConfig{PublicURL: "https://trax.example/"})
	ada, bob, eve, cid := addMailUser(t, f, "ada"), addMailUser(t, f, "bob"), addMailUser(t, f, "eve"), addMailUser(t, f, "cid")
	noMail := f.addUser(t, "nomail")
	f.addProject(t, "TRAX", "IssueTrax")

	if _, err := email.SetEnabled(t.Context(), eve.ID, false); err != nil {
		t.Fatal(err)
	}

	err := email.Deliver(t.Context(), domain.IssueNotification{
		Kind: domain.NotifyComment, Actor: ada.ID, Recipients: []domain.UserID{bob.ID, eve.ID, cid.ID, noMail.ID},
		Project: "TRAX", Issue: 7, Title: "Login bug", Excerpt: "Looks fixed",
	})
	if err == nil || !strings.Contains(err.Error(), "smtp down") {
		t.Fatalf("Deliver() = %v, want the failing mail's error", err)
	}

	if got := mailer.to(); !slices.Equal(got, []string{"bob@example.com"}) {
		t.Fatalf("mailed %v, want only bob (eve opted out, cid failed, nomail has no address)", got)
	}

	m := mailer.sent[0]
	if m.ToName != "bob" || m.Subject != "[TRAX-7] Login bug" || m.Thread != "TRAX-7" {
		t.Fatalf("mail = %+v", m)
	}

	for _, want := range []string{"ada commented on TRAX-7 “Login bug”:", "> Looks fixed", "https://trax.example/p/TRAX/issues/7"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text %q lacks %q", m.Text, want)
		}
	}
}

func TestEmailService_DeliverGerman(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	mailer := &fakeMailer{}
	email := service.NewEmailService(f.repos, mailer, service.EmailConfig{PublicURL: "https://trax.example", Language: "de"})
	bob := addMailUser(t, f, "bob")
	f.addProject(t, "TRAX", "IssueTrax")

	// The actor is unknown: "Jemand" (someone) did it.
	err := email.Deliver(t.Context(), domain.IssueNotification{
		Kind: domain.NotifyStatus, Actor: domain.UserID(uuid.New()), Recipients: []domain.UserID{bob.ID},
		Project: "TRAX", Issue: 1, Title: "Drucker", Status: domain.StatusClosed,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(mailer.sent) != 1 || !strings.Contains(mailer.sent[0].Text, "Jemand hat den Status von TRAX-1 „Drucker“ auf Geschlossen gesetzt.") {
		t.Fatalf("mails = %+v", mailer.sent)
	}
}

func TestEmailService_DeliverOnlyToPeopleWithAccess(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	mailer := &fakeMailer{}
	email := service.NewEmailService(f.repos, mailer, service.EmailConfig{})
	ada, bob, eve := addMailUser(t, f, "ada"), addMailUser(t, f, "bob"), addMailUser(t, f, "eve")
	f.addProject(t, "SEC", "Secret")

	if _, err := f.projects.Update(t.Context(), f.tester(t), "SEC", port.UpdateProjectInput{DefaultRole: new("none")}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.projects.SetMember(t.Context(), f.tester(t), "SEC", bob.ID, "viewer"); err != nil {
		t.Fatal(err)
	}

	err := email.Deliver(t.Context(), domain.IssueNotification{
		Kind: domain.NotifyAssigned, Actor: ada.ID, Recipients: []domain.UserID{bob.ID, eve.ID}, Project: "SEC", Issue: 1, Title: "x",
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := mailer.to(); !slices.Equal(got, []string{"bob@example.com"}) {
		t.Fatalf("mailed %v, want only the member bob", got)
	}
}

func TestEmailService_DisabledSendsNothing(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	email := service.NewEmailService(f.repos, nil, service.EmailConfig{})

	if err := email.Deliver(t.Context(), domain.IssueNotification{Recipients: []domain.UserID{testActor}}); err != nil {
		t.Fatalf("Deliver() = %v", err)
	}
}
