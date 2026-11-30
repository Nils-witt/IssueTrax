package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that PushService satisfies the driving port.
var _ port.PushService = (*PushService)(nil)

// PushService implements port.PushService.
type PushService struct {
	repos Repositories
	// sender is nil when push is not configured.
	sender port.PushSender
	opts   options
}

// NewPushService returns a PushService sending through sender. A nil
// sender disables push: Settings reports it and Subscribe refuses.
func NewPushService(repos Repositories, sender port.PushSender, opts ...Option) *PushService {
	return &PushService{repos: repos, sender: sender, opts: newOptions(opts)}
}

// Settings reports whether push is enabled and the key to subscribe with.
func (s *PushService) Settings() port.PushSettings {
	if s.sender == nil {
		return port.PushSettings{}
	}

	return port.PushSettings{Enabled: true, PublicKey: s.sender.PublicKey()}
}

// Subscribe stores actor's subscription.
func (s *PushService) Subscribe(ctx context.Context, actor domain.UserID, in port.SubscribePushInput) error {
	if s.sender == nil {
		return domain.ErrPushDisabled
	}

	sub, err := domain.NewPushSubscription(domain.PushSubscriptionID(s.opts.newID()), actor, in.Endpoint, in.P256dh, in.Auth, s.opts.now())
	if err != nil {
		return err
	}

	if err := s.repos.PushSubscriptions.Save(ctx, sub); err != nil {
		return fmt.Errorf("save push subscription: %w", err)
	}

	return nil
}

// Unsubscribe removes actor's subscription with endpoint.
func (s *PushService) Unsubscribe(ctx context.Context, actor domain.UserID, endpoint string) error {
	if err := s.repos.PushSubscriptions.DeleteByEndpoint(ctx, actor, endpoint); err != nil {
		return fmt.Errorf("delete push subscription: %w", err)
	}

	return nil
}

// Deliver sends n to the subscriptions of those recipients who may still
// see its project. A failed subscription does not stop the others; all
// failures are returned joined.
func (s *PushService) Deliver(ctx context.Context, n domain.IssueNotification) error {
	if s.sender == nil || len(n.Recipients) == 0 {
		return nil
	}

	recipients, err := s.withAccess(ctx, n.Recipients, n.Project)
	if err != nil || len(recipients) == 0 {
		return err
	}

	subs, err := s.repos.PushSubscriptions.ListByUsers(ctx, recipients)
	if err != nil {
		return fmt.Errorf("list push subscriptions: %w", err)
	}

	if len(subs) == 0 {
		return nil
	}

	payload, err := s.payload(ctx, n)
	if err != nil {
		return err
	}

	var errs []error

	for _, sub := range subs {
		err := s.sender.Send(ctx, sub, payload)

		switch {
		case errors.Is(err, port.ErrPushSubscriptionGone):
			if err := s.repos.PushSubscriptions.Delete(ctx, sub.ID); err != nil {
				errs = append(errs, fmt.Errorf("delete gone push subscription %s: %w", sub.ID, err))
			}
		case err != nil:
			errs = append(errs, fmt.Errorf("send push to subscription %s: %w", sub.ID, err))
		}
	}

	return errors.Join(errs...)
}

// withAccess returns the users among ids who may see project: admins and
// people with a role there. Unknown users are dropped.
func (s *PushService) withAccess(ctx context.Context, ids []domain.UserID, project domain.ProjectKey) ([]domain.UserID, error) {
	users, err := s.repos.Users.GetMany(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("get notification recipients: %w", err)
	}

	allowed := make([]domain.UserID, 0, len(users))

	for _, u := range users {
		if u.Admin {
			allowed = append(allowed, u.ID)
			continue
		}

		roles, err := s.repos.ProjectMembers.EffectiveRoles(ctx, u.ID)
		if err != nil {
			return nil, fmt.Errorf("get project roles of %s: %w", u.ID, err)
		}

		if roles[project].ValidMemberRole() {
			allowed = append(allowed, u.ID)
		}
	}

	return allowed, nil
}

// pushPayload is the JSON the service worker turns into a notification.
// It carries data, not text, so the worker can word it in the browser's
// language.
type pushPayload struct {
	Kind    domain.NotificationKind `json:"kind"`
	Key     string                  `json:"key"`
	Title   string                  `json:"title"`
	Actor   string                  `json:"actor,omitempty"`
	Status  domain.IssueStatus      `json:"status,omitempty"`
	Excerpt string                  `json:"excerpt,omitempty"`
	// URL is the app path to open when the notification is clicked.
	URL string `json:"url"`
}

func (s *PushService) payload(ctx context.Context, n domain.IssueNotification) ([]byte, error) {
	actor, err := s.repos.Users.Get(ctx, n.Actor)
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return nil, fmt.Errorf("get notification actor %s: %w", n.Actor, err)
	}

	number := strconv.FormatInt(n.Issue, 10)

	b, err := json.Marshal(pushPayload{
		Kind:    n.Kind,
		Key:     string(n.Project) + "-" + number,
		Title:   n.Title,
		Actor:   actor.DisplayName,
		Status:  n.Status,
		Excerpt: n.Excerpt,
		URL:     "/p/" + url.PathEscape(string(n.Project)) + "/issues/" + number,
	})
	if err != nil {
		return nil, fmt.Errorf("encode push payload: %w", err)
	}

	return b, nil
}
