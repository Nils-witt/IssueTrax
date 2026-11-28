package domain_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

func TestNewPushSubscription(t *testing.T) {
	t.Parallel()

	// An uncompressed P-256 point (RFC 8291 appendix A user agent key).
	key := []byte{
		0x04, 0x25, 0x71, 0xb2, 0xbe, 0xcd, 0xfd, 0xe3, 0x60, 0x55, 0x1a, 0xaf, 0x1e, 0xd0, 0xf4, 0xcd,
		0x36, 0x6c, 0x11, 0xce, 0xbe, 0x55, 0x5f, 0x89, 0xbc, 0xb7, 0xb1, 0x86, 0xa5, 0x33, 0x39, 0x17,
		0x31, 0x68, 0xec, 0xe2, 0xeb, 0xe0, 0x18, 0x59, 0x7b, 0xd3, 0x04, 0x79, 0xb8, 0x6e, 0x3c, 0x8f,
		0x8e, 0xce, 0xd5, 0x77, 0xca, 0x59, 0x18, 0x7e, 0x92, 0x46, 0x99, 0x0d, 0xb6, 0x82, 0x00, 0x8b, 0x0e,
	}
	auth := bytes.Repeat([]byte{7}, 16)

	tests := []struct {
		name     string
		endpoint string
		key      []byte
		auth     []byte
		field    string
	}{
		{name: "fcm", endpoint: "https://fcm.googleapis.com/fcm/send/abc"},
		{name: "mozilla", endpoint: "https://updates.push.services.mozilla.com/wpush/v2/abc"},
		{name: "apple", endpoint: "https://web.push.apple.com/abc"},
		{name: "windows", endpoint: "https://wns2-par02p.notify.windows.com/w/?token=abc"},
		{name: "upper-case host", endpoint: "https://FCM.googleapis.com/fcm/send/abc"},
		{name: "other host", endpoint: "https://evil.example/abc", field: "endpoint"},
		{name: "suffix lookalike", endpoint: "https://evilpush.apple.com.example/abc", field: "endpoint"},
		{name: "bare suffix", endpoint: "https://push.apple.com.evil/abc", field: "endpoint"},
		{name: "http", endpoint: "http://fcm.googleapis.com/fcm/send/abc", field: "endpoint"},
		{name: "port", endpoint: "https://fcm.googleapis.com:8443/fcm/send/abc", field: "endpoint"},
		{name: "credentials", endpoint: "https://user@fcm.googleapis.com/fcm/send/abc", field: "endpoint"},
		{name: "too long", endpoint: "https://fcm.googleapis.com/" + strings.Repeat("a", 2048), field: "endpoint"},
		{name: "empty", endpoint: "", field: "endpoint"},
		{name: "bad key", endpoint: "https://fcm.googleapis.com/x", key: bytes.Repeat([]byte{4}, 65), field: "keys.p256dh"},
		{name: "short auth", endpoint: "https://fcm.googleapis.com/x", auth: auth[:15], field: "keys.auth"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			k, a := key, auth
			if tt.key != nil {
				k = tt.key
			}

			if tt.auth != nil {
				a = tt.auth
			}

			sub, err := domain.NewPushSubscription(domain.PushSubscriptionID(uuid.New()), domain.UserID(uuid.New()), tt.endpoint, k, a, testNow)

			if tt.field == "" {
				if err != nil || sub.Endpoint != tt.endpoint || !bytes.Equal(sub.Auth, auth) {
					t.Fatalf("NewPushSubscription() = %+v, %v", sub, err)
				}

				return
			}

			wantFields(t, err, map[string]string{tt.field: domain.FieldInvalid})
		})
	}
}

func TestNewIssueNotification(t *testing.T) {
	t.Parallel()

	ada, bob, eve := domain.UserID(uuid.New()), domain.UserID(uuid.New()), domain.UserID(uuid.New())
	issue := domain.Issue{Number: 42, Title: strings.Repeat("é", 300)}

	n, ok := domain.NewIssueNotification(domain.NotifyComment, ada, []domain.UserID{bob, ada, eve, bob}, issue, "TRAX")
	if !ok || !slices.Equal(n.Recipients, []domain.UserID{bob, eve}) || n.Issue != 42 || n.Project != "TRAX" || n.Actor != ada {
		t.Fatalf("NewIssueNotification() = %+v, %v", n, ok)
	}

	if utf8.RuneCountInString(n.Title) != 200 || !strings.HasSuffix(n.Title, "…") {
		t.Fatalf("title = %q (%d runes)", n.Title, utf8.RuneCountInString(n.Title))
	}

	if n = n.WithExcerpt("  line one\n\n line\ttwo "); n.Excerpt != "line one line two" {
		t.Fatalf("excerpt = %q", n.Excerpt)
	}

	if _, ok := domain.NewIssueNotification(domain.NotifyAssigned, ada, []domain.UserID{ada}, issue, "TRAX"); ok {
		t.Fatal("notification for the actor alone, want none")
	}
}
