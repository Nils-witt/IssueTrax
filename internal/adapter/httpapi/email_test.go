package httpapi_test

import (
	"net/http"
	"testing"
)

func TestEmailSettings(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	wantStatus(t, env.do(t, env.client, http.MethodGet, "/api/me/email-notifications", ""), http.StatusUnauthorized)

	env.login(t, env.client, "/")

	type settings struct {
		Available bool `json:"available"`
		Enabled   bool `json:"enabled"`
	}

	get := func() settings {
		t.Helper()

		resp := env.do(t, env.client, http.MethodGet, "/api/me/email-notifications", "")
		wantStatus(t, resp, http.StatusOK)

		var got settings
		resp.json(t, &got)

		return got
	}

	// The test server has no SMTP server, but people can still choose.
	if got := get(); got.Available || !got.Enabled {
		t.Fatalf("GET = %+v, want unavailable and enabled", got)
	}

	resp := env.do(t, env.client, http.MethodPut, "/api/me/email-notifications", `{"enabled":false}`)
	wantStatus(t, resp, http.StatusOK)

	var put settings
	if resp.json(t, &put); put.Enabled {
		t.Fatalf("PUT = %+v", put)
	}

	if got := get(); got.Enabled {
		t.Fatalf("GET after PUT = %+v", got)
	}

	wantStatus(t, env.do(t, env.client, http.MethodPut, "/api/me/email-notifications", `{}`), http.StatusUnprocessableEntity)
}
