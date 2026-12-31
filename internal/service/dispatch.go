package service

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"
	"vpn-bot/internal/client/panel"
	"vpn-bot/internal/repository"
)

func (s *SubscriptionService) ReconcilePending(ctx context.Context, limit int) (int, error) {
	if s.master == nil {
		return 0, panel.ErrPermanent
	}
	age, err := s.jobs.Oldest(ctx)
	if err != nil {
		return 0, err
	}
	if age > 5*time.Minute {
		slog.Warn("entitlement delivery overdue", "oldest_seconds", int64(age.Seconds()))
	}
	var failed error
	for i := 0; i < limit; i++ {
		if ctx.Err() != nil {
			return i, ctx.Err()
		}
		j, err := s.jobs.Claim(ctx, s.turn.Add(1)%5 == 0)
		if err != nil || j == nil {
			return i, errors.Join(failed, err)
		}
		attempt, cancel := context.WithTimeout(ctx, 75*time.Second)
		uri, e := s.deliver(attempt, j)
		cancel()
		category := ""
		var delay time.Duration
		if errors.Is(e, repository.ErrSuperseded) {
			category = "superseded"
		} else if e != nil {
			category = "transient"
			if errors.Is(e, panel.ErrPermanent) {
				category = "configuration"
			}
			if j.Failures > 0 {
				delay = time.Second * time.Duration(1<<min(10, j.Failures+2))
				delay += time.Duration(rand.Int64N(int64(delay / 4)))
			}
			slog.Warn("master delivery incomplete", "category", category, "revoking", j.Remove, "retry_seconds", int(delay.Seconds()))
			failed = e
		}
		finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err = s.jobs.Finish(finish, j, category, uri, s.master.fingerprint, delay)
		stop()
		if err != nil {
			return i, err
		}
	}
	return limit, failed
}

func (s *SubscriptionService) SchedulePolicy(ctx context.Context) error {
	return s.jobs.SchedulePolicy(ctx, s.master.fingerprint)
}
