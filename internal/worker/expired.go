package worker

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"
)

type subscriptions interface {
	DisableExpiredSubscriptions(context.Context) (int, error)
	ReconcilePending(context.Context, int) (int, error)
}
type Health struct{ expiration, delivery atomic.Int64 }

func (h *Health) Fresh() bool {
	return time.Since(time.Unix(h.expiration.Load(), 0)) < 2*time.Minute && time.Since(time.Unix(h.delivery.Load(), 0)) < 3*time.Minute
}
func (h *Health) Expire(ctx context.Context, s subscriptions, wake chan<- struct{}) {
	for ctx.Err() == nil {
		batch, cancel := context.WithTimeout(ctx, 20*time.Second)
		count, err := s.DisableExpiredSubscriptions(batch)
		cancel()
		if err != nil {
			slog.Error("expiration scan failed")
		} else {
			h.expiration.Store(time.Now().Unix())
		}
		if count > 0 {
			select {
			case wake <- struct{}{}:
			default:
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}
func (h *Health) Deliver(ctx context.Context, s subscriptions, wake <-chan struct{}) {
	for ctx.Err() == nil {
		batch, cancel := context.WithTimeout(ctx, 90*time.Second)
		done, err := s.ReconcilePending(batch, 50)
		cancel()
		if err != nil {
			slog.Warn("delivery pass incomplete")
		} else {
			h.delivery.Store(time.Now().Unix())
		}
		if done == 50 && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-time.After(10 * time.Second):
		}
	}
}
