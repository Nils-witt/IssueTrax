// Package webpush sends Web Push messages: payloads are encrypted for the
// browser (RFC 8291, aes128gcm content coding of RFC 8188) and requests
// are signed with the server's VAPID key (RFC 8292).
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

const (
	// recordSize is the record size announced in the content coding
	// header. Messages are always a single record.
	recordSize = 4096
	// publicKeyBytes is the length of an uncompressed P-256 point, the
	// key ID of the content coding header.
	publicKeyBytes = 65
	// headerBytes is salt (16) + record size (4) + key ID length (1) +
	// application server public key.
	headerBytes = 16 + 4 + 1 + publicKeyBytes
	// MaxPayloadBytes is the largest payload Send accepts: push services
	// take bodies up to 4096 bytes, which must also hold the header, the
	// padding delimiter and the AES-GCM tag.
	MaxPayloadBytes = recordSize - headerBytes - 1 - 16
	// ttl is how long the push service keeps a message for an offline
	// browser.
	ttl = 24 * time.Hour
	// tokenLifetime is how long a VAPID token is valid (RFC 8292 allows up
	// to 24 hours).
	tokenLifetime = 12 * time.Hour
	// sendTimeout bounds one request to a push service.
	sendTimeout = 15 * time.Second
	// maxErrorBody bounds how much of an error answer is read.
	maxErrorBody = 1 << 10
)

// Compile-time check that Sender satisfies the driven port.
var _ port.PushSender = (*Sender)(nil)

// Config configures a Sender.
type Config struct {
	// PrivateKey is the VAPID private key: a P-256 scalar, base64url
	// encoded (as printed by GenerateKey).
	PrivateKey string
	// Subject is a mailto: or https: URL push services can contact the
	// operator at.
	Subject string
	// Client sends the requests. Optional; it must not follow redirects.
	Client *http.Client
}

// Sender implements port.PushSender.
type Sender struct {
	key       *ecdsa.PrivateKey
	signer    jose.Signer
	publicKey string
	subject   string
	client    *http.Client
	now       func() time.Time
}

// New returns a Sender signing with cfg.PrivateKey.
func New(cfg Config) (*Sender, error) {
	raw, err := decodeBase64URL(cfg.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("decode vapid private key: %w", err)
	}

	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, fmt.Errorf("parse vapid private key: %w", err)
	}

	public, err := key.PublicKey.Bytes()
	if err != nil {
		return nil, fmt.Errorf("encode vapid public key: %w", err)
	}

	u, err := url.Parse(cfg.Subject)
	if err != nil || (u.Scheme != "mailto" && u.Scheme != "https") || (u.Opaque == "" && u.Host == "") {
		return nil, fmt.Errorf("vapid subject %q must be a mailto: or https: URL", cfg.Subject)
	}

	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		return nil, fmt.Errorf("create vapid signer: %w", err)
	}

	client := cfg.Client
	if client == nil {
		client = &http.Client{
			Timeout: sendTimeout,
			// security: endpoints are limited to known push services
			// (domain.NewPushSubscription); never follow them elsewhere.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}

	return &Sender{
		key: key, signer: signer, publicKey: base64.RawURLEncoding.EncodeToString(public),
		subject: cfg.Subject, client: client, now: time.Now,
	}, nil
}

// GenerateKey returns a new VAPID key pair, base64url encoded: the private
// key for Config.PrivateKey and the public key browsers subscribe with.
func GenerateKey() (privateKey, publicKey string, err error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("generate vapid key: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(key.Bytes()), base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

// PublicKey returns the VAPID public key (base64url, uncompressed point).
func (s *Sender) PublicKey() string { return s.publicKey }

// Send encrypts payload for sub and posts it to the subscription's push
// service.
func (s *Sender) Send(ctx context.Context, sub domain.PushSubscription, payload []byte) error {
	if len(payload) > MaxPayloadBytes {
		return fmt.Errorf("push payload of %d bytes exceeds %d", len(payload), MaxPayloadBytes)
	}

	endpoint, err := url.Parse(sub.Endpoint)
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" {
		return fmt.Errorf("invalid push endpoint %q", sub.Endpoint)
	}

	body, err := encrypt(payload, sub.P256dh, sub.Auth)
	if err != nil {
		return err
	}

	token, err := s.token(endpoint.Scheme + "://" + endpoint.Host)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build push request: %w", err)
	}

	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", strconv.Itoa(int(ttl/time.Second)))
	req.Header.Set("Urgency", "normal")
	req.Header.Set("Authorization", "vapid t="+token+", k="+s.publicKey)

	// security: the endpoint host was checked against the known push
	// services when the browser subscribed (domain.NewPushSubscription).
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("post push message: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	detail, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return port.ErrPushSubscriptionGone
	default:
		return fmt.Errorf("push service answered %s: %s", resp.Status, strings.TrimSpace(string(detail)))
	}
}

// token returns a VAPID JWT for the push service at audience (an origin).
func (s *Sender) token(audience string) (string, error) {
	claims := jwt.Claims{
		Audience: jwt.Audience{audience},
		Expiry:   jwt.NewNumericDate(s.now().Add(tokenLifetime)),
		Subject:  s.subject,
	}

	token, err := jwt.Signed(s.signer).Claims(claims).Serialize()
	if err != nil {
		return "", fmt.Errorf("sign vapid token: %w", err)
	}

	return token, nil
}

// encrypt encrypts plaintext for the browser key uaPublic and secret auth
// with a fresh key pair and salt.
func encrypt(plaintext, uaPublic, auth []byte) ([]byte, error) {
	asKey, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate message key: %w", err)
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}

	return encryptWith(plaintext, uaPublic, auth, asKey, salt)
}

// encryptWith is encrypt with a given application server key and salt
// (RFC 8291 section 3.4, RFC 8188 section 2).
func encryptWith(plaintext, uaPublic, auth []byte, asKey *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	ua, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, fmt.Errorf("parse subscription key: %w", err)
	}

	secret, err := asKey.ECDH(ua)
	if err != nil {
		return nil, fmt.Errorf("ecdh: %w", err)
	}

	asPublic := asKey.PublicKey().Bytes()

	keyInfo := "WebPush: info\x00" + string(uaPublic) + string(asPublic)

	ikm, err := hkdf.Key(sha256.New, secret, auth, keyInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("derive ikm: %w", err)
	}

	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, fmt.Errorf("derive content key: %w", err)
	}

	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, fmt.Errorf("derive nonce: %w", err)
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}

	out := make([]byte, 0, headerBytes+len(plaintext)+1+gcm.Overhead())
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, publicKeyBytes)
	out = append(out, asPublic...)

	// The single, last record ends with the padding delimiter 0x02.
	record := append(append(make([]byte, 0, len(plaintext)+1), plaintext...), 0x02)

	return gcm.Seal(out, nonce, record, nil), nil
}

// decodeBase64URL decodes base64url with or without padding.
func decodeBase64URL(s string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(s), "="))
	if err != nil {
		return nil, errors.New("not base64url")
	}

	return b, nil
}
