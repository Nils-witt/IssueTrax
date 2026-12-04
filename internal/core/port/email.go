package port

import (
	"context"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

// Mail is a plain-text email to one person.
type Mail struct {
	// To is the recipient's address; ToName their display name (optional).
	To     string
	ToName string
	// Subject is a single line.
	Subject string
	// Text is the body; lines end with "\n".
	Text string
	// Thread names the conversation the mail belongs to (e.g. an issue
	// key), so mail clients group the mails about one issue. Optional.
	Thread string
}

// MailSender is the driven port that delivers an email.
type MailSender interface {
	Send(ctx context.Context, m Mail) error
}

// EmailSettings is a user's view of notification emails.
type EmailSettings struct {
	// Available is false when the server cannot send email.
	Available bool
	// Enabled is the user's choice to receive notification emails.
	Enabled bool
}

// EmailService is the driving port for notification emails.
type EmailService interface {
	// Settings returns actor's email settings.
	Settings(ctx context.Context, actor domain.UserID) (EmailSettings, error)
	// SetEnabled turns actor's notification emails on or off. The choice
	// is kept even while the server cannot send email.
	SetEnabled(ctx context.Context, actor domain.UserID, on bool) (EmailSettings, error)
	// Deliver emails n to those recipients who want emails and may see its
	// project.
	Deliver(ctx context.Context, n domain.IssueNotification) error
}
