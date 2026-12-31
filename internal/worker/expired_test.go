package worker

import (
	"context"
	"testing"
	"time"
)

type blocked struct{ started, expired chan struct{} }

func (b blocked) DisableExpiredSubscriptions(ctx context.Context) (int, error) {
	close(b.expired)
	<-ctx.Done()
	return 0, ctx.Err()
}
func (b blocked) ReconcilePending(ctx context.Context, _ int) (int, error) {
	close(b.started)
	<-ctx.Done()
	return 0, ctx.Err()
}
func TestExpirationIndependent(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b := blocked{make(chan struct{}), make(chan struct{})}
	var h Health
	go h.Deliver(ctx, b, nil)
	<-b.started
	go h.Expire(ctx, b, nil)
	select {
	case <-b.expired:
	case <-time.After(time.Second):
		t.Fatal("expiration blocked by delivery")
	}
	if h.Fresh() {
		t.Fatal("reported stale workers as healthy")
	}
}
