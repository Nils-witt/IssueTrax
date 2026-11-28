package port

import (
	"context"
	"errors"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

// ErrPushSubscriptionGone is returned by PushSender when the push service
// reports that a subscription expired or was revoked; it should be deleted.
var ErrPushSubscriptionGone = errors.New("push subscription is gone")

// PushSettings tells browsers whether and how to subscribe.
type PushSettings struct {
	Enabled bool
	// PublicKey is the VAPID application server key (base64url, uncompressed
	// P-256 point) browsers pass to PushManager.subscribe. Empty when disabled.
	PublicKey string
}

// SubscribePushInput is a browser's PushSubscription.
type SubscribePushInput struct {
	Endpoint string
	P256dh   []byte
	Auth     []byte
}

// PushService is the driving port for managing Web Push subscriptions and
// delivering notifications.
type PushService interface {
	Settings() PushSettings
	// Subscribe stores (or takes over) the subscription for actor. It fails
	// with domain.ErrPushDisabled when push is not configured.
	Subscribe(ctx context.Context, actor domain.UserID, in SubscribePushInput) error
	// Unsubscribe removes actor's subscription with endpoint, if any.
	Unsubscribe(ctx context.Context, actor domain.UserID, endpoint string) error
	// Deliver sends n to every subscription of its recipients and removes
	// subscriptions the push service reports gone.
	Deliver(ctx context.Context, n domain.IssueNotification) error
}

// IssueNotifier is the driven port services hand issue notifications to
// after their transaction committed. NotifyIssue must not block: delivery
// is best effort.
type IssueNotifier interface {
	NotifyIssue(ctx context.Context, n domain.IssueNotification)
}

// PushSender is the driven port that delivers an encrypted Web Push message.
type PushSender interface {
	// PublicKey is the VAPID public key (base64url) subscriptions are bound to.
	PublicKey() string
	// Send delivers payload to sub. It returns ErrPushSubscriptionGone when
	// the subscription no longer exists at the push service.
	Send(ctx context.Context, sub domain.PushSubscription, payload []byte) error
}

// PushSubscriptionRepository is the driven port for persisting push
// subscriptions.
//
// Save inserts sub or, when its endpoint is already stored, replaces that
// row's user, keys and creation time (keeping its ID): a browser has one
// subscription, owned by whoever subscribed last. ListByUsers orders by
// creation time. Delete and DeleteByEndpoint ignore unknown subscriptions.
type PushSubscriptionRepository interface {
	Save(ctx context.Context, sub domain.PushSubscription) error
	ListByUsers(ctx context.Context, users []domain.UserID) ([]domain.PushSubscription, error)
	Delete(ctx context.Context, id domain.PushSubscriptionID) error
	DeleteByEndpoint(ctx context.Context, user domain.UserID, endpoint string) error
}
