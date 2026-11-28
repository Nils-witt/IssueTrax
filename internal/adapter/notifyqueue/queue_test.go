package notifyqueue_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"nilswitt.dev/issuetrax/internal/adapter/notifyqueue"
	"nilswitt.dev/issuetrax/internal/core/domain"
)

type deliverFunc func(ctx context.Context, n domain.IssueNotification) error

func (f deliverFunc) Deliver(ctx context.Context, n domain.IssueNotification) error { return f(ctx, n) }

func TestQueue_DeliversInOrder(t *testing.T) {
	t.Parallel()

	q := notifyqueue.New(4, slog.New(slog.DiscardHandler))
	got := make(chan int64, 4)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		q.Run(ctx, deliverFunc(func(_ context.Context, n domain.IssueNotification) error {
			got <- n.Issue

			return errors.New("logged, not fatal")
		}))
	}()

	for i := range int64(3) {
		q.NotifyIssue(t.Context(), domain.IssueNotification{Issue: i + 1})
	}

	for want := range int64(3) {
		select {
		case n := <-got:
			if n != want+1 {
				t.Fatalf("delivered issue %d, want %d", n, want+1)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("notification not delivered")
		}
	}

	cancel()
	<-done
}

func TestQueue_DropsWhenFull(t *testing.T) {
	t.Parallel()

	q := notifyqueue.New(1, slog.New(slog.DiscardHandler))

	// Nobody runs the queue: the second notification must not block.
	q.NotifyIssue(t.Context(), domain.IssueNotification{Issue: 1})
	q.NotifyIssue(t.Context(), domain.IssueNotification{Issue: 2})

	ctx, cancel := context.WithCancel(t.Context())

	var delivered []int64

	q.Run(ctx, deliverFunc(func(_ context.Context, n domain.IssueNotification) error {
		delivered = append(delivered, n.Issue)

		cancel()

		return nil
	}))

	if len(delivered) != 1 || delivered[0] != 1 {
		t.Fatalf("delivered = %v, want [1]", delivered)
	}
}
