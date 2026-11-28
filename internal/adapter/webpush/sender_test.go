package webpush

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Values from RFC 8291 appendix A.
const (
	rfcPlaintext = "When I grow up, I want to be a watermelon"
	rfcASPrivate = "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"
	rfcUAPublic  = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	rfcUAPrivate = "q1dXpw3UpT5VOmu_cf_v6ih07Aems3njxI-JWgLcM94"
	rfcSalt      = "DGv6ra1nlYgDCS1FRnbzlw"
	rfcAuth      = "BTBZMqHH6r4Tts7J_aSIgg"
	rfcHeader    = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8"
	rfcCipher    = "8pfeW0KbunFT06SuDKoJH9Ql87S1QUrdirN6GcG7sFz1y1sqLgVi1VhjVkHsUoEsbI_0LpXMuGvnzQ"
)

func b64(t *testing.T, s string) []byte {
	t.Helper()

	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("decode %q: %v", s, err)
	}

	return b
}

func TestEncryptWith_RFC8291Vector(t *testing.T) {
	t.Parallel()

	asKey, err := ecdh.P256().NewPrivateKey(b64(t, rfcASPrivate))
	if err != nil {
		t.Fatal(err)
	}

	got, err := encryptWith([]byte(rfcPlaintext), b64(t, rfcUAPublic), b64(t, rfcAuth), asKey, b64(t, rfcSalt))
	if err != nil {
		t.Fatal(err)
	}

	want := append(b64(t, rfcHeader), b64(t, rfcCipher)...)
	if !bytes.Equal(got, want) {
		t.Fatalf("encryptWith() =\n%x\nwant\n%x", got, want)
	}
}

// decrypt is the browser side of encryptWith, for round-trip tests.
func decrypt(t *testing.T, body []byte, uaKey *ecdh.PrivateKey, auth []byte) []byte {
	t.Helper()

	if len(body) < headerBytes || binary.BigEndian.Uint32(body[16:20]) != recordSize || body[20] != 65 {
		t.Fatalf("bad header %x", body[:min(len(body), headerBytes)])
	}

	salt, asPublic := body[:16], body[21:headerBytes]

	as, err := ecdh.P256().NewPublicKey(asPublic)
	if err != nil {
		t.Fatal(err)
	}

	secret, err := uaKey.ECDH(as)
	if err != nil {
		t.Fatal(err)
	}

	ikm, _ := hkdf.Key(sha256.New, secret, auth, "WebPush: info\x00"+string(uaKey.PublicKey().Bytes())+string(asPublic), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)

	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)

	record, err := gcm.Open(nil, nonce, body[headerBytes:], nil)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	if record[len(record)-1] != 0x02 {
		t.Fatalf("record does not end with the last-record delimiter: %x", record)
	}

	return record[:len(record)-1]
}

func TestSender_Send(t *testing.T) {
	t.Parallel()

	priv, pub, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}

	uaKey, err := ecdh.P256().NewPrivateKey(b64(t, rfcUAPrivate))
	if err != nil {
		t.Fatal(err)
	}

	auth := b64(t, rfcAuth)

	var (
		got  *http.Request
		body []byte
	)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)

		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)

	s, err := New(Config{PrivateKey: priv, Subject: "mailto:ops@example.com", Client: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}

	if s.PublicKey() != pub {
		t.Fatalf("PublicKey() = %q, want %q", s.PublicKey(), pub)
	}

	sub := domain.PushSubscription{Endpoint: srv.URL + "/push/abc", P256dh: uaKey.PublicKey().Bytes(), Auth: auth}

	if err := s.Send(t.Context(), sub, []byte(`{"hello":"world"}`)); err != nil {
		t.Fatalf("Send() = %v", err)
	}

	if got.URL.Path != "/push/abc" || got.Header.Get("Content-Encoding") != "aes128gcm" || got.Header.Get("TTL") != "86400" {
		t.Fatalf("request = %s %v", got.URL, got.Header)
	}

	if plain := decrypt(t, body, uaKey, auth); string(plain) != `{"hello":"world"}` {
		t.Fatalf("decrypted payload = %q", plain)
	}

	checkVAPID(t, got.Header.Get("Authorization"), s, srv.URL)
}

func TestSender_SendErrors(t *testing.T) {
	t.Parallel()

	priv, _, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)

	s, err := New(Config{PrivateKey: priv, Subject: "mailto:ops@example.com", Client: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}

	send := func(path string, payload []byte) error {
		return s.Send(t.Context(), domain.PushSubscription{Endpoint: srv.URL + path, P256dh: b64(t, rfcUAPublic), Auth: b64(t, rfcAuth)}, payload)
	}

	for _, status := range []string{"404", "410"} {
		if err := send("/"+status, []byte("x")); !errors.Is(err, port.ErrPushSubscriptionGone) {
			t.Errorf("Send() on %s = %v, want ErrPushSubscriptionGone", status, err)
		}
	}

	if err := send("/429", []byte("x")); err == nil || errors.Is(err, port.ErrPushSubscriptionGone) {
		t.Errorf("Send() on 429 = %v, want a plain error", err)
	}

	if err := send("/201", make([]byte, MaxPayloadBytes+1)); err == nil {
		t.Error("Send(oversized) = nil error")
	}

	if err := send("/201", make([]byte, MaxPayloadBytes)); err != nil {
		t.Errorf("Send(largest payload) = %v", err)
	}
}

// checkVAPID verifies the "vapid t=<jwt>, k=<key>" header.
func checkVAPID(t *testing.T, header string, s *Sender, audience string) {
	t.Helper()

	rest, ok := strings.CutPrefix(header, "vapid t=")
	token, key, ok2 := strings.Cut(rest, ", k=")

	if !ok || !ok2 || key != s.PublicKey() {
		t.Fatalf("Authorization = %q", header)
	}

	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		t.Fatal(err)
	}

	var claims jwt.Claims
	if err := parsed.Claims(&s.key.PublicKey, &claims); err != nil {
		t.Fatalf("verify vapid token: %v", err)
	}

	err = claims.ValidateWithLeeway(jwt.Expected{AnyAudience: jwt.Audience{audience}, Time: time.Now()}, 0)
	if err != nil || claims.Subject != "mailto:ops@example.com" {
		t.Fatalf("claims = %+v, %v", claims, err)
	}
}

func TestNew_Errors(t *testing.T) {
	t.Parallel()

	priv, _, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct{ name, key, subject string }{
		{name: "not base64", key: "!!!", subject: "mailto:a@b.c"},
		{name: "wrong length", key: "AAAA", subject: "mailto:a@b.c"},
		{name: "http subject", key: priv, subject: "http://trax.example"},
		{name: "empty subject", key: priv, subject: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := New(Config{PrivateKey: tt.key, Subject: tt.subject}); err == nil {
				t.Fatal("New() = nil error")
			}
		})
	}

	if _, err := New(Config{PrivateKey: priv + "=", Subject: "https://trax.example"}); err != nil {
		t.Fatalf("New(padded key) = %v", err)
	}
}
