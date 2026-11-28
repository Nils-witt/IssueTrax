// Package notifyqueue decouples issue notifications from the requests that
// cause them: services hand notifications to a Queue (port.IssueNotifier)
// without waiting, and a background worker delivers them.
//
// The queue lives in memory, so notifications still queued when the
// process stops are lost. Delivery is best effort anyway.
package notifyqueue

import (
	"context"
	"log/slog"
	"time"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// deliverTimeout bounds the delivery of one notification to all its
// recipients' browsers.
const deliverTimeout = time.Minute

// Compile-time check that Queue satisfies the driven port.
var _ port.IssueNotifier = (*Queue)(nil)

// Deliverer delivers one notification (port.PushService).
type Deliverer interface {
	Deliver(ctx context.Context, n domain.IssueNotification) error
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
