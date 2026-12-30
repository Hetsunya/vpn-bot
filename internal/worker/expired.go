// Package worker contains background application jobs.
package worker

import (
	"context"
	"log/slog"
	"time"
)

type subscriptions interface {
	DisableExpiredSubscriptions(context.Context) (int, error)
	SyncActiveSubscriptions(context.Context) (int, error)
	ReconcilePending(context.Context, int) (int, error)
}

// Run immediately after startup, then rest between batches even on failure.
func RunSubscriptions(ctx context.Context, s subscriptions) {
	for ctx.Err() == nil {
		expired, err := s.DisableExpiredSubscriptions(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			slog.Error("expiration batch failed")
		}
		queued, err := s.SyncActiveSubscriptions(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			slog.Error("could not schedule new nodes")
		}
		done, err := s.ReconcilePending(ctx, 100)
		if err != nil && ctx.Err() == nil {
			slog.Warn("node reconciliation incomplete")
		}
		if expired+queued+done > 0 {
			slog.Info("subscription batch", "expired", expired, "queued", queued, "synchronized", done)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
