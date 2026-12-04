package smtpmail_test

import (
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"nilswitt.dev/issuetrax/internal/adapter/smtpmail"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// received is what fakeServer got in one SMTP conversation.
type received struct {
	from, rcpt string
	data       string
}

// fakeServer answers one SMTP conversation on a local port, offering
// STARTTLS when starttls is set (but failing it), and reports what it got.
func fakeServer(t *testing.T, starttls bool) (addr string, got <-chan received) {
	t.Helper()

	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = ln.Close() })

	ch := make(chan received, 1)

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		tp := textproto.NewConn(conn)

		var r received

		reply := func(line string) { _ = tp.PrintfLine("%s", line) }
		reply("220 fake ESMTP")

		for {
			line, err := tp.ReadLine()
			if err != nil {
				return
			}

			verb, arg, _ := strings.Cut(line, " ")

			switch strings.ToUpper(verb) {
			case "EHLO":
				if starttls {
					reply("250-fake")
					reply("250 STARTTLS")
				} else {
					reply("250 fake")
				}
			case "STARTTLS":
				reply("454 TLS not available")
			case "MAIL":
				r.from = arg

				reply("250 ok")
			case "RCPT":
				r.rcpt = arg

				reply("250 ok")
			case "DATA":
				reply("354 go on")

				// DotReader undoes dot-stuffing and turns CRLF into LF.
				b, err := io.ReadAll(tp.DotReader())
				if err != nil {
					return
				}

				r.data = string(b)

				reply("250 queued")
			case "QUIT":
				reply("221 bye")

				ch <- r

				return
			default:
				reply("502 unknown")
			}
		}
	}()

	return ln.Addr().String(), ch
}

func TestSender_Send(t *testing.T) {
	t.Parallel()

	addr, got := fakeServer(t, false)

	s, err := smtpmail.New(smtpmail.Config{URL: "smtp+insecure://" + addr, From: "IssueTrax <trax@example.com>", HelloName: "test"})
	if err != nil {
		t.Fatal(err)
	}

	err = s.Send(t.Context(), port.Mail{
		To: "bob@example.com", ToName: "Bob\r\nBcc: eve@example.com", Subject: "[TRAX-7] Lögin\r\nBcc: eve@example.com",
		Text: "Hello\n.\nLine with = sign\n", Thread: "TRAX-7",
	})
	if err != nil {
		t.Fatalf("Send() = %v", err)
	}

	r := <-got
	if r.from != "FROM:<trax@example.com>" || r.rcpt != "TO:<bob@example.com>" {
		t.Fatalf("envelope = %q, %q", r.from, r.rcpt)
	}

	checkMessage(t, r.data)
}

// checkMessage checks the message TestSender_Send sends.
func checkMessage(t *testing.T, data string) {
	t.Helper()

	msg, err := mail.ReadMessage(strings.NewReader(data))
	if err != nil {
		t.Fatalf("message %q: %v", data, err)
	}

	if bcc := msg.Header.Get("Bcc"); bcc != "" {
		t.Fatalf("Bcc header injected: %q", bcc)
	}

	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || subject != "[TRAX-7] Lögin Bcc: eve@example.com" {
		t.Fatalf("Subject = %q, %v", subject, err)
	}

	to, err := mail.ParseAddress(msg.Header.Get("To"))
	if err != nil || to.Address != "bob@example.com" || to.Name != "Bob Bcc: eve@example.com" {
		t.Fatalf("To = %+v, %v", to, err)
	}

	for name, want := range map[string]string{
		"From":           `"IssueTrax" <trax@example.com>`,
		"References":     "<TRAX-7@example.com>",
		"Auto-Submitted": "auto-generated",
		"Content-Type":   "text/plain; charset=utf-8",
	} {
		if got := msg.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	if id := msg.Header.Get("Message-ID"); !strings.HasSuffix(id, "@example.com>") {
		t.Errorf("Message-ID = %q", id)
	}

	body, err := io.ReadAll(quotedprintable.NewReader(msg.Body))
	if err != nil || string(body) != "Hello\n.\nLine with = sign\n" {
		t.Fatalf("body = %q, %v", body, err)
	}
}

func TestSender_RequiresStartTLS(t *testing.T) {
	t.Parallel()

	for name, starttls := range map[string]bool{"not offered": false, "failing": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			addr, _ := fakeServer(t, starttls)

			s, err := smtpmail.New(smtpmail.Config{URL: "smtp://" + addr, From: "trax@example.com"})
			if err != nil {
				t.Fatal(err)
			}

			if err := s.Send(t.Context(), port.Mail{To: "bob@example.com", Subject: "x", Text: "x"}); err == nil {
				t.Fatal("Send() without TLS = nil error")
			}
		})
	}
}

func TestSender_InvalidRecipient(t *testing.T) {
	t.Parallel()

	s, err := smtpmail.New(smtpmail.Config{URL: "smtp+insecure://127.0.0.1:1", From: "trax@example.com"})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Send(t.Context(), port.Mail{To: "bob@example.com\r\nRCPT TO:<eve@example.com>"}); err == nil {
		t.Fatal("Send(invalid recipient) = nil error")
	}
}

func TestNew_Errors(t *testing.T) {
	t.Parallel()

	for _, cfg := range []smtpmail.Config{
		{URL: "http://mail.example.com", From: "trax@example.com"},
		{URL: "smtp://", From: "trax@example.com"},
		{URL: "smtp://mail.example.com/path", From: "trax@example.com"},
		{URL: "smtp://mail.example.com?x=1", From: "trax@example.com"},
		{URL: "smtp://mail.example.com", From: "not an address"},
		{URL: "smtp://mail.example.com", From: ""},
	} {
		if _, err := smtpmail.New(cfg); err == nil {
			t.Errorf("New(%+v) = nil error", cfg)
		}
	}
}
