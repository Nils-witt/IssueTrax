package httpapi

import (
	"encoding/base64"
	"net/http"
	"strings"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// pushSettingsResponse tells the SPA whether it can offer notifications.
type pushSettingsResponse struct {
	Enabled bool `json:"enabled"`
	// PublicKey is the VAPID key for PushManager.subscribe (base64url).
	PublicKey string `json:"publicKey,omitempty"`
}

// pushSubscriptionRequest is PushSubscription.toJSON() of the Push API.
type pushSubscriptionRequest struct {
	Endpoint string `json:"endpoint"`
	// ExpirationTime is sent by browsers and ignored.
	ExpirationTime *float64 `json:"expirationTime"`
	Keys           struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// GET /api/push: whether and how browsers can subscribe.
func (h *Handler) pushSettings(w http.ResponseWriter, _ *http.Request, _ domain.User) {
	s := h.push.Settings()
	writeJSON(w, http.StatusOK, pushSettingsResponse{Enabled: s.Enabled, PublicKey: s.PublicKey})
}

// POST /api/push/subscriptions: subscribe this browser for the caller.
func (h *Handler) subscribePush(w http.ResponseWriter, r *http.Request, user domain.User) {
	var req pushSubscriptionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeRequestError(w, r, err)
		return
	}

	fields := map[string]string{}
	p256dh := decodePushKey(req.Keys.P256dh, "keys.p256dh", fields)
	auth := decodePushKey(req.Keys.Auth, "keys.auth", fields)

	if len(fields) > 0 {
		h.writeDomainError(w, r, domain.NewValidationError(fields))
		return
	}

	err := h.push.Subscribe(r.Context(), user.ID, port.SubscribePushInput{Endpoint: req.Endpoint, P256dh: p256dh, Auth: auth})
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/push/subscriptions?endpoint=: unsubscribe a browser of the
// caller. Unknown endpoints are ignored.
func (h *Handler) unsubscribePush(w http.ResponseWriter, r *http.Request, user domain.User) {
	endpoint := r.URL.Query().Get("endpoint")
	if endpoint == "" {
		h.writeDomainError(w, r, domain.NewValidationError(map[string]string{"endpoint": domain.FieldRequired}))
		return
	}

	if err := h.push.Unsubscribe(r.Context(), user.ID, endpoint); err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// decodePushKey decodes a base64url key (padding optional), recording
// field as invalid in fields when it is not.
func decodePushKey(s, field string, fields map[string]string) []byte {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil || len(b) == 0 {
		fields[field] = domain.FieldInvalid
	}

	return b
}
