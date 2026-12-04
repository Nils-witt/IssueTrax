// Package smtpmail sends plain-text emails through an SMTP server
// (port.MailSender).
//
// The server is given as a URL:
//
//	smtps://user:password@mail.example.com:465       implicit TLS
//	smtp://user:password@mail.example.com:587        STARTTLS, required
//	smtp+insecure://localhost:1025                   no TLS (local relays, development)
//
// User and password are optional and must be percent-encoded; with them
// the sender authenticates with AUTH PLAIN, which net/smtp only allows
// over TLS or to localhost.
package smtpmail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"nilswitt.dev/issuetrax/internal/core/port"
)

// sendTimeout bounds one SMTP conversation when ctx has no earlier deadline.
const sendTimeout = 30 * time.Second

// Compile-time check that Sender satisfies the driven port.
var _ port.MailSender = (*Sender)(nil)

// Transport security of the connection to the server.
type security int

const (
	implicitTLS security = iota
	startTLS
	insecure
)

// Config configures a Sender.
type Config struct {
	// URL is the SMTP server (see the package documentation).
	URL string
	// From is the sender, e.g. "IssueTrax <trax@example.com>".
	From string
	// HelloName is the name sent with EHLO. Optional; defaults to the
	// host name.
	HelloName string
}

// Sender implements port.MailSender.
type Sender struct {
	addr      string
	host      string
	security  security
	auth      smtp.Auth
	from      mail.Address
	helloName string
	now       func() time.Time
}

// New returns a Sender for cfg.
func New(cfg Config) (*Sender, error) {
	s := &Sender{helloName: cfg.HelloName, now: time.Now}

	if err := s.parseURL(cfg.URL); err != nil {
		return nil, err
	}

	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("invalid sender address %q: %w", cfg.From, err)
	}

	s.from = *from

	if s.helloName == "" {
		if s.helloName, err = os.Hostname(); err != nil || s.helloName == "" {
			s.helloName = "localhost"
		}
	}

	return s, nil
}

// parseURL sets the server address, transport security and credentials
// from the SMTP URL raw.
func (s *Sender) parseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("invalid smtp url")
	}

	var defaultPort string

	switch u.Scheme {
	case "smtps":
		s.security, defaultPort = implicitTLS, "465"
	case "smtp":
		s.security, defaultPort = startTLS, "587"
	case "smtp+insecure":
		s.security, defaultPort = insecure, "25"
	default:
		return fmt.Errorf("smtp url scheme %q: want smtps, smtp or smtp+insecure", u.Scheme)
	}

	s.host = u.Hostname()
	if s.host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return errors.New("smtp url must be scheme://[user:password@]host[:port]")
	}

	port := u.Port()
	if port == "" {
		port = defaultPort
	}

	s.addr = net.JoinHostPort(s.host, port)

	if u.User != nil {
		password, _ := u.User.Password()
		s.auth = smtp.PlainAuth("", u.User.Username(), password, s.host)
	}

	return nil
}

// Send delivers m.
func (s *Sender) Send(ctx context.Context, m port.Mail) error {
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return fmt.Errorf("invalid recipient address: %w", err)
	}

	msg, err := s.message(*to, m)
	if err != nil {
		return err
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, sendTimeout)
		defer cancel()
	}

	conn, err := s.dial(ctx)
	if err != nil {
		return fmt.Errorf("connect to smtp server: %w", err)
	}

	// Give up when ctx ends, also in the middle of the conversation.
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)

	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	if err := s.converse(conn, to.Address, msg); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("send mail: %w", ctx.Err())
		}

		return err
	}

	return nil
}

func (s *Sender) dial(ctx context.Context) (net.Conn, error) {
	if s.security == implicitTLS {
		d := tls.Dialer{Config: s.tlsConfig()}
		return d.DialContext(ctx, "tcp", s.addr)
	}

	var d net.Dialer

	return d.DialContext(ctx, "tcp", s.addr)
}

func (s *Sender) tlsConfig() *tls.Config {
	return &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}
}

// converse runs the SMTP conversation that delivers msg to rcpt over conn
// and closes conn.
func (s *Sender) converse(conn net.Conn, rcpt string, msg []byte) error {
	c, err := smtp.NewClient(conn, s.host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp greeting: %w", err)
	}
	defer func() { _ = c.Close() }()

	if err := s.handshake(c); err != nil {
		return err
	}

	if err := transfer(c, s.from.Address, rcpt, msg); err != nil {
		return err
	}

	if err := c.Quit(); err != nil {
		return fmt.Errorf("smtp quit: %w", err)
	}

	return nil
}

// handshake greets the server, secures the connection with STARTTLS when
// configured and authenticates.
func (s *Sender) handshake(c *smtp.Client) error {
	if err := c.Hello(s.helloName); err != nil {
		return fmt.Errorf("smtp hello: %w", err)
	}

	if s.security == startTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("smtp server does not offer STARTTLS (use smtp+insecure:// to send without TLS)")
		}

		if err := c.StartTLS(s.tlsConfig()); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}

	if s.auth != nil {
		if err := c.Auth(s.auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}

	return nil
}

// transfer sends msg from sender to rcpt.
func transfer(c *smtp.Client, sender, rcpt string, msg []byte) error {
	if err := c.Mail(sender); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}

	if err := c.Rcpt(rcpt); err != nil {
		return fmt.Errorf("smtp rcpt to: %w", err)
	}

	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}

	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("smtp write message: %w", err)
	}

	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp end message: %w", err)
	}

	return nil
}

// threadChars are the characters kept of a thread name in message IDs.
var threadChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// message renders m for the recipient to as a MIME message with CRLF line endings.
func (s *Sender) message(to mail.Address, m port.Mail) ([]byte, error) {
	to.Name = strings.Join(strings.Fields(m.ToName), " ")
	host := s.from.Address[strings.LastIndexByte(s.from.Address, '@')+1:]

	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, fmt.Errorf("generate message id: %w", err)
	}

	var b bytes.Buffer

	header := func(name, value string) { b.WriteString(name + ": " + value + "\r\n") }

	header("From", s.from.String())
	header("To", to.String())
	// security: Fields drops CR and LF, so the subject cannot add headers.
	header("Subject", mime.QEncoding.Encode("utf-8", strings.Join(strings.Fields(m.Subject), " ")))
	header("Date", s.now().Format(time.RFC1123Z))
	header("Message-ID", "<"+hex.EncodeToString(id)+"@"+host+">")

	if thread := threadChars.ReplaceAllString(m.Thread, ""); thread != "" {
		ref := "<" + thread + "@" + host + ">"
		header("References", ref)
		header("In-Reply-To", ref)
	}

	header("Auto-Submitted", "auto-generated")
	header("X-Auto-Response-Suppress", "All")
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")

	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(m.Text)); err != nil {
		return nil, fmt.Errorf("encode mail body: %w", err)
	}

	if err := qp.Close(); err != nil {
		return nil, fmt.Errorf("encode mail body: %w", err)
	}

	return b.Bytes(), nil
}
