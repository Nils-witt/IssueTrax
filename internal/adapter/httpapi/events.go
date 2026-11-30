package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

const (
	// eventsPingInterval keeps idle connections alive through proxies and
	// detects dead peers.
	eventsPingInterval = 30 * time.Second
	// eventsReauthInterval is how often the caller's credentials are checked
	// again, so a connection ends soon after sign-out, session expiry or key
	// revocation.
	eventsReauthInterval = time.Minute
	// eventsWriteTimeout bounds each message and ping.
	eventsWriteTimeout = 10 * time.Second
)

// Close codes of /api/events besides the standard ones. 4000-4999 are
// reserved for applications.
const (
	// closeUnauthorized: the credentials are no longer valid; reconnecting
	// needs a new sign-in.
	closeUnauthorized websocket.StatusCode = 4401
)

// changeMessage is the JSON text message sent for each committed change. It
// names what changed, not the new data: clients reload through the API.
type changeMessage struct {
	Type    domain.ChangeKind `json:"type"`
	Project domain.ProjectKey `json:"project"`
	Issue   int64             `json:"issue,omitempty"`
}

// events streams change notifications over a WebSocket: GET /api/events.
//
// The connection is server-to-client only; a data message from the client
// closes it. Clients that get disconnected have missed changes and should
// reload what they show after reconnecting.
func (h *Handler) events(w http.ResponseWriter, r *http.Request, _ domain.User) {
	// The server's read/write timeouts are meant for ordinary requests and
	// would cut this long-lived connection.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	// Subscribe before the handshake completes, so no change committed after
	// the client sees the connection open is missed.
	subCtx, unsubscribe := context.WithCancel(r.Context())
	defer unsubscribe()

	changes := h.changes.Subscribe(subCtx)

	// Accept rejects browser handshakes whose Origin is neither the request
	// host nor the public URL (cross-site WebSocket hijacking); GET is not
	// covered by the CSRF middleware.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.wsOrigins})
	if err != nil {
		h.logger.DebugContext(r.Context(), "websocket handshake rejected", slog.Any("error", err))
		return // Accept has answered the request.
	}
	defer func() { _ = conn.CloseNow() }()

	// CloseRead answers pings and close frames; its ctx ends with the connection.
	ctx := conn.CloseRead(subCtx)

	status, reason := h.streamChanges(ctx, r, conn, changes, grantOf(r))
	if r.Context().Err() != nil {
		status, reason = websocket.StatusGoingAway, "server shutting down"
	}

	// Fails harmlessly when the client already closed the connection.
	_ = conn.Close(status, reason)
}

// streamChanges writes the changes grant may hear about to conn until it
// should close, and says with which status. Re-authentication also picks up
// changed grants; for people it also happens on a project change they may
// not hear about yet, since that may be a new project or new membership.
func (h *Handler) streamChanges(
	ctx context.Context, r *http.Request, conn *websocket.Conn, changes <-chan domain.Change, grant domain.Grant,
) (websocket.StatusCode, string) {
	ping := time.NewTicker(eventsPingInterval)
	defer ping.Stop()

	reauth := time.NewTicker(eventsReauthInterval)
	defer reauth.Stop()

	for {
		select {
		case <-ctx.Done():
			return websocket.StatusNormalClosure, ""

		case c, ok := <-changes:
			if !ok {
				return websocket.StatusTryAgainLater, "fell behind"
			}

			g, status, reason, ok := h.deliver(ctx, r, conn, grant, c)
			if !ok {
				return status, reason
			}

			grant = g

		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, eventsWriteTimeout)
			err := conn.Ping(pctx)

			cancel()

			if err != nil {
				return websocket.StatusPolicyViolation, "ping timeout"
			}

		case <-reauth.C:
			g, status, reason, ok := h.reauthenticate(ctx, r)
			if !ok {
				return status, reason
			}

			grant = g
		}
	}
}

// deliver writes c to conn when grant allows it. A person's grant is
// re-read first when they may not hear about a project change yet, since
// that may be a new project or a new membership. It returns the grant to
// use from now on, or how to close the connection.
func (h *Handler) deliver(
	ctx context.Context, r *http.Request, conn *websocket.Conn, grant domain.Grant, c domain.Change,
) (domain.Grant, websocket.StatusCode, string, bool) {
	if !grant.AllowsChange(c) && c.Kind == domain.ChangeProject && grant.ProjectRoles != nil {
		g, status, reason, ok := h.reauthenticate(ctx, r)
		if !ok {
			return domain.Grant{}, status, reason, false
		}

		grant = g
	}

	if !grant.AllowsChange(c) {
		return grant, 0, "", true
	}

	if err := h.writeChange(ctx, conn, c); err != nil {
		return domain.Grant{}, websocket.StatusInternalError, "write failed", false
	}

	return grant, 0, "", true
}

// reauthenticate re-checks the credentials of r and returns the caller's
// current grant, or how to close the connection when that fails.
func (h *Handler) reauthenticate(ctx context.Context, r *http.Request) (domain.Grant, websocket.StatusCode, string, bool) {
	_, g, err := h.authenticate(r)
	if _, isDomain := errors.AsType[*domain.Error](err); isDomain {
		return domain.Grant{}, closeUnauthorized, "credentials no longer valid", false
	}

	if err != nil {
		h.logger.WarnContext(ctx, "websocket re-authentication failed", slog.Any("error", err))
		return domain.Grant{}, websocket.StatusTryAgainLater, "try again later", false
	}

	return g, 0, "", true
}

func (h *Handler) writeChange(ctx context.Context, conn *websocket.Conn, c domain.Change) error {
	wctx, cancel := context.WithTimeout(ctx, eventsWriteTimeout)
	defer cancel()

	return wsjson.Write(wctx, conn, changeMessage{Type: c.Kind, Project: c.Project, Issue: c.Issue})
}
