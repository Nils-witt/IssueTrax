package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that EmailService satisfies the driving port.
var _ port.EmailService = (*EmailService)(nil)

// EmailConfig configures the notification emails.
type EmailConfig struct {
	// PublicURL is the origin links in emails point to, e.g.
	// https://trax.example.com.
	PublicURL string
	// Language is the language emails are written in: "en" (the default)
	// or "de".
	Language string
}

// EmailService implements port.EmailService.
type EmailService struct {
	repos Repositories
	// sender is nil when email is not configured.
	sender    port.MailSender
	publicURL string
	texts     emailTexts
}

// NewEmailService returns an EmailService sending through sender. A nil
// sender disables sending; users can still record their choice.
func NewEmailService(repos Repositories, sender port.MailSender, cfg EmailConfig) *EmailService {
	texts, ok := emailLanguages[cfg.Language]
	if !ok {
		texts = emailLanguages["en"]
	}

	return &EmailService{repos: repos, sender: sender, publicURL: strings.TrimSuffix(cfg.PublicURL, "/"), texts: texts}
}

// Settings returns actor's email settings.
func (s *EmailService) Settings(ctx context.Context, actor domain.UserID) (port.EmailSettings, error) {
	u, err := s.repos.Users.Get(ctx, actor)
	if err != nil {
		return port.EmailSettings{}, fmt.Errorf("get user: %w", err)
	}

	return port.EmailSettings{Available: s.sender != nil, Enabled: u.EmailNotifications}, nil
}

// SetEnabled stores actor's choice.
func (s *EmailService) SetEnabled(ctx context.Context, actor domain.UserID, on bool) (port.EmailSettings, error) {
	if err := s.repos.Users.SetEmailNotifications(ctx, actor, on); err != nil {
		return port.EmailSettings{}, fmt.Errorf("set email notifications: %w", err)
	}

	return port.EmailSettings{Available: s.sender != nil, Enabled: on}, nil
}

// Deliver emails n to each recipient who wants emails and may still see
// its project. A failed email does not stop the others; all failures are
// returned joined.
func (s *EmailService) Deliver(ctx context.Context, n domain.IssueNotification) error {
	if s.sender == nil || len(n.Recipients) == 0 {
		return nil
	}

	users, err := usersWithAccess(ctx, s.repos, n.Recipients, n.Project)
	if err != nil {
		return err
	}

	var to []domain.User

	for _, u := range users {
		if u.WantsEmail() {
			to = append(to, u)
		}
	}

	if len(to) == 0 {
		return nil
	}

	actor, err := s.repos.Users.Get(ctx, n.Actor)
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return fmt.Errorf("get notification actor %s: %w", n.Actor, err)
	}

	m := s.mail(n, actor.DisplayName)

	var errs []error

	for _, u := range to {
		m.To, m.ToName = u.Email, u.DisplayName

		if err := s.sender.Send(ctx, m); err != nil {
			errs = append(errs, fmt.Errorf("email notification to user %s: %w", u.ID, err))
		}
	}

	return errors.Join(errs...)
}

// mail words n, made by actorName, without a recipient.
func (s *EmailService) mail(n domain.IssueNotification, actorName string) port.Mail {
	t := s.texts
	key := string(n.Project) + "-" + strconv.FormatInt(n.Issue, 10)

	if actorName == "" {
		actorName = t.someone
	}

	r := strings.NewReplacer(
		"{actor}", actorName,
		"{issue}", key+" "+t.quote(n.Title),
		"{status}", t.status(n.Status),
	)

	var b strings.Builder

	switch n.Kind {
	case domain.NotifyAssigned:
		b.WriteString(r.Replace(t.assigned))
	case domain.NotifyStatus:
		b.WriteString(r.Replace(t.statusChanged))
	case domain.NotifyComment:
		b.WriteString(r.Replace(t.commented))
		// The excerpt is the comment's start on one line (WithExcerpt).
		b.WriteString("\n\n> " + n.Excerpt)
	}

	b.WriteString("\n\n" + t.open + "\n" + s.publicURL + issuePath(n.Project, n.Issue) + "\n")
	b.WriteString("\n-- \n" + t.footer + "\n")

	return port.Mail{
		Subject: "[" + key + "] " + n.Title,
		Text:    b.String(),
		Thread:  key,
	}
}

// emailTexts are the texts of notification emails in one language.
// Placeholders: {actor}, {issue} (key and quoted title), {status}.
type emailTexts struct {
	assigned      string
	statusChanged string
	commented     string
	open          string
	footer        string
	someone       string
	quoteOpen     string
	quoteClose    string
	statuses      map[domain.IssueStatus]string
}

func (t emailTexts) quote(s string) string { return t.quoteOpen + s + t.quoteClose }

func (t emailTexts) status(s domain.IssueStatus) string {
	if name, ok := t.statuses[s]; ok {
		return name
	}

	return string(s)
}

var emailLanguages = map[string]emailTexts{
	"en": {
		assigned:      "{actor} assigned you to {issue}.",
		statusChanged: "{actor} set the status of {issue} to {status}.",
		commented:     "{actor} commented on {issue}:",
		open:          "Open the issue:",
		footer: "You get this email because you are involved in this issue.\n" +
			"Turn notification emails off with the bell in IssueTrax's top bar.",
		someone:    "Someone",
		quoteOpen:  "“",
		quoteClose: "”",
		statuses: map[domain.IssueStatus]string{
			domain.StatusDraft: "Draft", domain.StatusOpen: "Open", domain.StatusClosed: "Closed", domain.StatusArchived: "Archived",
		},
	},
	"de": {
		assigned:      "{actor} hat dir {issue} zugewiesen.",
		statusChanged: "{actor} hat den Status von {issue} auf {status} gesetzt.",
		commented:     "{actor} hat {issue} kommentiert:",
		open:          "Zum Issue:",
		footer: "Du erhältst diese E-Mail, weil du an diesem Issue beteiligt bist.\n" +
			"E-Mail-Benachrichtigungen schaltest du über die Glocke in der oberen Leiste von IssueTrax ab.",
		someone:    "Jemand",
		quoteOpen:  "„",
		quoteClose: "“",
		statuses: map[domain.IssueStatus]string{
			domain.StatusDraft: "Entwurf", domain.StatusOpen: "Offen", domain.StatusClosed: "Geschlossen", domain.StatusArchived: "Archiviert",
		},
	},
}
