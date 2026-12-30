package worker

import (
	"context"
	"errors"
	"testing"
	"time"
)

type batch struct {
	cancel    context.CancelFunc
	limit     int
	scheduled bool
}

func (b *batch) DisableExpiredSubscriptions(context.Context) (int, error) {
	return 1, errors.New("one row failed")
}
func (b *batch) SyncActiveSubscriptions(context.Context) (int, error) {
	b.scheduled = true
	return 0, nil
}
func (b *batch) ReconcilePending(_ context.Context, limit int) (int, error) {
	b.limit = limit
	b.cancel()
	return 0, nil
}
func TestWorkerIsBoundedAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b := &batch{cancel: cancel}
	done := make(chan struct{})
	go func() { RunSubscriptions(ctx, b); close(done) }()
	select {
	case <-done:
		if !b.scheduled || b.limit != 100 {
			t.Fatal("skipped or unbounded retry")
		}
	case <-time.After(time.Second):
		t.Fatal("worker ignored cancellation")
	}
}

type cancelledBatch struct{ batch }

func (b *cancelledBatch) DisableExpiredSubscriptions(context.Context) (int, error) {
	b.cancel()
	return 0, context.Canceled
}

func TestCancellationStopsBetweenPhases(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b := &cancelledBatch{batch{cancel: cancel}}
	RunSubscriptions(ctx, b)
	if b.scheduled || b.limit != 0 {
		t.Fatal("queued work during shutdown")
	}
}
