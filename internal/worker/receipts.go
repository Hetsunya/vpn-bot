package worker

import (
	"context"
	"log/slog"
	"time"

	"vpn-bot/internal/model"
	"vpn-bot/internal/repository"
)

// Both the checkout fast path and recovery use the same atomic claim.
type Receipts struct {
	Store    repository.ReceiptStore
	Payments repository.PaymentRepo
	Send     func(context.Context, model.Payment) (refresh func(), state string, retrySeconds int)
}

func (r Receipts) Notify(ctx context.Context, p model.Payment) func() {
	claimed, err := r.Store.Claim(ctx, p.ID)
	if err != nil {
		slog.Error("receipt claim failed")
	}
	if !claimed {
		return nil
	}
	refresh, state, delay := r.Send(ctx, p)
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := r.Store.Finish(finish, p.ID, state, delay); err != nil {
		slog.Error("could not persist receipt outcome")
	}
	if state != "sent" {
		slog.Warn("receipt delivery incomplete", "state", state)
	}
	return refresh
}

func (r Receipts) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		ids, err := r.Store.Pending(ctx)
		if err != nil {
			slog.Error("cannot read pending receipts")
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			p, err := r.Payments.GetByID(ctx, id)
			if err != nil {
				slog.Error("receipt payment lookup failed")
				continue
			}
			if refresh := r.Notify(ctx, *p); refresh != nil {
				refresh()
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
