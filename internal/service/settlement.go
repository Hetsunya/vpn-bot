package service

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
)

// Poll known orders independently of history. An offset scan helps find older
// confirmations and orphans. Neither ordering nor payload lookup is required.
func (s *PaymentService) Recover(ctx context.Context, store repository.Settlements, m payment.Method) error {
	if err := store.Uncertain(ctx, m); err != nil {
		return err
	}
	ids, err := store.Due(ctx, m)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	check := func(id string, paid bool) error {
		p, e := s.payments.GetByProviderInvoiceID(ctx, m.ID, id)
		if errors.Is(e, repository.ErrNotFound) {
			return store.Review(ctx, m, id, "unmatched settlement")
		}
		if e != nil {
			return e
		}
		if paid {
			blocked, err := store.Blocked(ctx, p.ID)
			if err != nil || blocked {
				return err
			}
		}
		if p.Account != m.Account {
			return store.Review(ctx, m, id, "verify account provenance")
		}
		if p.Status == "applied" {
			return nil
		}
		if p.Status != "active" && p.Status != "expired" {
			return store.Review(ctx, m, id, "inconsistent order state")
		}
		result, e := s.verify(ctx, p)
		if errors.Is(e, errMismatch) || e == nil && paid && result.Status != model.Confirmed {
			return store.Review(ctx, m, id, "invoice or terms mismatch")
		}
		if e != nil {
			slog.Warn("invoice verification deferred", "provider", m.ID)
		}
		return store.Retry(ctx, p.ID, e != nil)
	}
	for _, id := range ids {
		if err := check(id, false); err != nil {
			return err
		}
		seen[id] = true
	}
	history, ok := s.providers.Get(m.ID).(payment.PaidHistory)
	if !ok {
		return nil
	}
	offset, err := store.Cursor(ctx, m)
	if err != nil {
		return err
	}
	page, err := history.PaidPage(ctx, offset, 50)
	if err != nil {
		return err
	}
	for _, id := range page {
		if !seen[id] {
			if err := check(id, true); err != nil {
				return err
			}
			seen[id] = true
		}
	}
	next := 0
	if len(page) == 50 {
		next = offset + 45
	}
	return store.Advance(ctx, m, next)
}

func (s *PaymentService) RunRecovery(ctx context.Context, store repository.Settlements) {
	failures := 0
	for ctx.Err() == nil {
		failed := false
		for _, m := range s.Methods() {
			batch, cancel := context.WithTimeout(ctx, 45*time.Second)
			err := s.Recover(batch, store, m)
			cancel()
			if err != nil {
				failed = true
				slog.Warn("settlement sweep incomplete", "provider", m.ID)
			}
		}
		if failed {
			failures = min(5, failures+1)
		} else {
			failures = 0
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute << failures):
		}
	}
}
