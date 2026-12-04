package httpapi

import (
	"net/http"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// emailSettingsResponse tells the SPA whether the caller gets notification
// emails.
type emailSettingsResponse struct {
	// Available is false when the server cannot send email.
	Available bool `json:"available"`
	Enabled   bool `json:"enabled"`
}

// emailSettingsRequest turns notification emails on or off.
type emailSettingsRequest struct {
	Enabled *bool `json:"enabled"`
}

func toEmailSettingsResponse(s port.EmailSettings) emailSettingsResponse {
	return emailSettingsResponse{Available: s.Available, Enabled: s.Enabled}
}

// GET /api/me/email-notifications: the caller's email settings.
func (h *Handler) emailSettings(w http.ResponseWriter, r *http.Request, user domain.User) {
	s, err := h.email.Settings(r.Context(), user.ID)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toEmailSettingsResponse(s))
}

// PUT /api/me/email-notifications: turn the caller's notification emails
// on or off.
func (h *Handler) setEmailSettings(w http.ResponseWriter, r *http.Request, user domain.User) {
	var req emailSettingsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeRequestError(w, r, err)
		return
	}

	if req.Enabled == nil {
		h.writeDomainError(w, r, domain.NewValidationError(map[string]string{"enabled": domain.FieldRequired}))
		return
	}

	s, err := h.email.SetEnabled(r.Context(), user.ID, *req.Enabled)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toEmailSettingsResponse(s))
}
