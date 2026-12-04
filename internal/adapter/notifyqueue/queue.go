// Package notifyqueue decouples issue notifications from the requests that
// cause them: services hand notifications to a Queue (port.IssueNotifier)
// without waiting, and a background worker delivers them.
//
// The queue lives in memory, so notifications still queued when the
// process stops are lost. Delivery is best effort anyway.
package notifyqueue

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// deliverTimeout bounds the delivery of one notification to all its
// recipients' browsers and mailboxes.
const deliverTimeout = time.Minute

// Compile-time check that Queue satisfies the driven port.
var _ port.IssueNotifier = (*Queue)(nil)

// Deliverer delivers one notification (port.PushService, port.EmailService).
type Deliverer interface {
	Deliver(ctx context.Context, n domain.IssueNotification) error
}

// All delivers each notification through every one of its Deliverers in
// turn; one failing does not keep the others from trying.
type All []Deliverer

// Deliver hands n to each Deliverer and returns their errors joined.
func (a All) Deliver(ctx context.Context, n domain.IssueNotification) error {
	errs := make([]error, 0, len(a))
	for _, d := range a {
		errs = append(errs, d.Deliver(ctx, n))
	}

	return errors.Join(errs...)
}

// Queue buffers notifications for Run. The zero value is not usable; call New.
type Queue struct {
	ch     chan domain.IssueNotification
	logger *slog.Logger
}

// New returns a Queue holding up to size notifications.
func New(size int, logger *slog.Logger) *Queue {
	return &Queue{ch: make(chan domain.IssueNotification, size), logger: logger}
}

// NotifyIssue queues n without blocking; when the queue is full, n is
// dropped and logged.
func (q *Queue) NotifyIssue(ctx context.Context, n domain.IssueNotification) {
	select {
	case q.ch <- n:
	default:
		q.logger.WarnContext(ctx, "notification queue full; notification dropped",
			slog.String("kind", string(n.Kind)), slog.String("project", string(n.Project)), slog.Int64("issue", n.Issue))
	}
}

// Run delivers queued notifications one at a time until ctx is done.
func (q *Queue) Run(ctx context.Context, d Deliverer) {
	for {
		select {
		case <-ctx.Done():
			return
		case n := <-q.ch:
			q.deliver(ctx, d, n)
		}
	}
}

func (q *Queue) deliver(ctx context.Context, d Deliverer, n domain.IssueNotification) {
	ctx, cancel := context.WithTimeout(ctx, deliverTimeout)
	defer cancel()

	if err := d.Deliver(ctx, n); err != nil && ctx.Err() == nil {
		q.logger.ErrorContext(ctx, "notification delivery failed",
			slog.String("kind", string(n.Kind)), slog.String("project", string(n.Project)), slog.Int64("issue", n.Issue),
			slog.Any("error", err))
	}
}
