package domain

import (
	"crypto/ecdh"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	// maxPushEndpointBytes bounds a subscription's endpoint URL.
	maxPushEndpointBytes = 2048
	// pushAuthSecretBytes is the length of a subscription's auth secret
	// (RFC 8291 section 3.2).
	pushAuthSecretBytes = 16
	// maxNotificationTextRunes bounds the issue title and comment excerpt a
	// notification carries, so the encrypted message stays below the 4 KiB
	// push services accept.
	maxNotificationTextRunes = 200
)

// pushServiceHosts and pushServiceSuffixes are the push services browsers
// subscribe at (Chrome/Edge/Opera via FCM, Firefox, Safari, legacy Edge).
// Only endpoints there are accepted, so a subscription cannot make the
// server send requests to arbitrary hosts.
var (
	pushServiceHosts    = []string{"fcm.googleapis.com", "android.googleapis.com"}
	pushServiceSuffixes = []string{".push.services.mozilla.com", ".push.apple.com", ".notify.windows.com"}
)

// PushSubscriptionID is a push subscription's internal identifier.
type PushSubscriptionID uuid.UUID

func (id PushSubscriptionID) String() string { return uuid.UUID(id).String() }

// PushSubscription is one browser's Web Push subscription for a user
// (the PushSubscription of the Push API). The endpoint identifies it.
type PushSubscription struct {
	ID     PushSubscriptionID
	UserID UserID
	// Endpoint is the push service URL messages are posted to.
	Endpoint string
	// P256dh is the browser's public key (uncompressed P-256 point).
	P256dh []byte
	// Auth is the browser's 16-byte authentication secret.
	Auth      []byte
	CreatedAt time.Time
}

// NewPushSubscription validates and builds a subscription of user.
func NewPushSubscription(id PushSubscriptionID, user UserID, endpoint string, p256dh, auth []byte, now time.Time) (PushSubscription, error) {
	f := fieldErrors{}

	endpoint = strings.TrimSpace(endpoint)
	if !validPushEndpoint(endpoint) {
		f.add("endpoint", FieldInvalid)
	}

	if _, err := ecdh.P256().NewPublicKey(p256dh); err != nil {
		f.add("keys.p256dh", FieldInvalid)
	}

	if len(auth) != pushAuthSecretBytes {
		f.add("keys.auth", FieldInvalid)
	}

	if err := f.err(); err != nil {
		return PushSubscription{}, err
	}

	return PushSubscription{
		ID: id, UserID: user, Endpoint: endpoint,
		P256dh: slices.Clone(p256dh), Auth: slices.Clone(auth), CreatedAt: now,
	}, nil
}

// validPushEndpoint reports whether endpoint is an https URL of a known
// push service.
func validPushEndpoint(endpoint string) bool {
	if endpoint == "" || len(endpoint) > maxPushEndpointBytes {
		return false
	}

	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}

	host := strings.ToLower(u.Hostname())
	if slices.Contains(pushServiceHosts, host) {
		return true
	}

	return slices.ContainsFunc(pushServiceSuffixes, func(s string) bool { return strings.HasSuffix(host, s) })
}

// NotificationKind says why someone is notified about an issue.
type NotificationKind string

// Notification kinds.
const (
	// NotifyAssigned: the recipient was assigned to the issue.
	NotifyAssigned NotificationKind = "assigned"
	// NotifyStatus: the issue's status changed.
	NotifyStatus NotificationKind = "status"
	// NotifyComment: someone commented on the issue.
	NotifyComment NotificationKind = "comment"
)

// IssueNotification tells people about something that happened to an
// issue they are involved in.
type IssueNotification struct {
	Kind NotificationKind
	// Actor made the change; Recipients never include them.
	Actor      UserID
	Recipients []UserID
	Project    ProjectKey
	Issue      int64
	Title      string
	// Status is the new status (NotifyStatus).
	Status IssueStatus
	// Excerpt is the start of the comment (NotifyComment).
	Excerpt string
}

// NewIssueNotification builds a notification for recipients without actor
// (each at most once); ok is false when nobody is left to notify. Title
// and excerpt are shortened to fit a push message.
func NewIssueNotification(kind NotificationKind, actor UserID, recipients []UserID, issue Issue, project ProjectKey) (IssueNotification, bool) {
	rs := slices.DeleteFunc(dedupe(recipients), func(id UserID) bool { return id == actor })
	if len(rs) == 0 {
		return IssueNotification{}, false
	}

	return IssueNotification{
		Kind: kind, Actor: actor, Recipients: rs,
		Project: project, Issue: issue.Number, Title: Shorten(issue.Title, maxNotificationTextRunes),
	}, true
}

// WithExcerpt returns n carrying the start of text as its excerpt.
func (n IssueNotification) WithExcerpt(text string) IssueNotification {
	n.Excerpt = Shorten(strings.Join(strings.Fields(text), " "), maxNotificationTextRunes)

	return n
}

// Shorten cuts s to at most maxRunes runes, ending with "…" when cut.
func Shorten(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}

	runes := []rune(s)

	return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
}
