package httpapi_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

const (
	testEndpoint = "https://fcm.googleapis.com/fcm/send/abc"
	// testP256dh and testAuth are a browser's keys from RFC 8291.
	testP256dh = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	testAuth   = "BTBZMqHH6r4Tts7J_aSIgg"
)

func TestPush_Settings(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	wantStatus(t, env.do(t, env.client, http.MethodGet, "/api/push", ""), http.StatusUnauthorized)

	env.login(t, env.client, "/")

	resp := env.do(t, env.client, http.MethodGet, "/api/push", "")
	wantStatus(t, resp, http.StatusOK)

	var got struct {
		Enabled   bool   `json:"enabled"`
		PublicKey string `json:"publicKey"`
	}
	resp.json(t, &got)

	if !got.Enabled || got.PublicKey != testVAPIDKey {
		t.Fatalf("GET /api/push = %+v", got)
	}
}

func TestPush_SubscribeAndUnsubscribe(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.login(t, env.client, "/")
	me := domain.UserID(uuid.MustParse(env.me(t, env.client)))

	body := `{"endpoint":"` + testEndpoint + `","expirationTime":null,"keys":{"p256dh":"` + testP256dh + `","auth":"` + testAuth + `"}}`
	wantStatus(t, env.do(t, env.client, http.MethodPost, "/api/push/subscriptions", body), http.StatusNoContent)
	// Subscribing again is fine: the browser keeps one subscription.
	wantStatus(t, env.do(t, env.client, http.MethodPost, "/api/push/subscriptions", body), http.StatusNoContent)

	subs, err := env.repos.PushSubscriptions.ListByUsers(t.Context(), []domain.UserID{me})
	if err != nil || len(subs) != 1 || subs[0].Endpoint != testEndpoint || len(subs[0].Auth) != 16 {
		t.Fatalf("stored subscriptions = %+v, %v", subs, err)
	}

	path := "/api/push/subscriptions?endpoint=" + url.QueryEscape(testEndpoint)
	wantStatus(t, env.do(t, env.client, http.MethodDelete, path, ""), http.StatusNoContent)
	wantStatus(t, env.do(t, env.client, http.MethodDelete, path, ""), http.StatusNoContent)

	if subs, _ := env.repos.PushSubscriptions.ListByUsers(t.Context(), []domain.UserID{me}); len(subs) != 0 {
		t.Fatalf("after DELETE subscriptions = %+v", subs)
	}

	resp := env.do(t, env.client, http.MethodDelete, "/api/push/subscriptions", "")
	wantStatus(t, resp, http.StatusUnprocessableEntity)
}

func TestPush_SubscribeValidation(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.login(t, env.client, "/")

	tests := []struct{ name, endpoint, p256dh, auth string }{
		{name: "unknown push service", endpoint: "https://internal.example/hook", p256dh: testP256dh, auth: testAuth},
		{name: "plain http", endpoint: "http://fcm.googleapis.com/fcm/send/abc", p256dh: testP256dh, auth: testAuth},
		{name: "bad key", endpoint: testEndpoint, p256dh: "BAAA", auth: testAuth},
		{name: "not base64", endpoint: testEndpoint, p256dh: testP256dh, auth: "***"},
	}

	for _, tt := range tests {
		body := `{"endpoint":"` + tt.endpoint + `","keys":{"p256dh":"` + tt.p256dh + `","auth":"` + tt.auth + `"}}`

		resp := env.do(t, env.client, http.MethodPost, "/api/push/subscriptions", body)
		if resp.status != http.StatusUnprocessableEntity || resp.errorCode(t) != domain.CodeValidationFailed {
			t.Errorf("%s: status = %d, body %s", tt.name, resp.status, resp.body)
		}
	}
}
