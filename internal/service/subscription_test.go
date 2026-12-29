package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"vpn-bot/internal/client/panel"
	"vpn-bot/internal/model"
)

type failedLookup struct{ unifiedSubs }

func (failedLookup) GetLatestByUserID(context.Context, int64) (*model.Subscription, error) {
	return nil, errors.New("database offline")
}

func TestSubscriptionLookupPropagatesFailure(t *testing.T) {
	s := NewSubscriptionService(failedLookup{}, multiServers{}, 0, unifiedNodes{})
	if _, err := s.Access(t.Context(), 42); err == nil {
		t.Fatal("lookup failure treated as missing subscription")
	}
}

type panelStub struct {
	provisionPanel
	lookup                 error
	adds, updates, deletes int
}

func (p *panelStub) GetClientContext(context.Context, string) (*panel.ClientInfo, error) {
	if p.lookup != nil {
		return nil, p.lookup
	}
	return &panel.ClientInfo{}, nil
}
func (p *panelStub) AddClientContext(context.Context, []int, string, string, string, int64, int64) error {
	p.adds++
	return nil
}
func (p *panelStub) UpdateClientContext(context.Context, string, *panel.ClientInfo, int64, int64) error {
	p.updates++
	return nil
}
func (p *panelStub) DeleteClientContext(context.Context, string) error { p.deletes++; return nil }

func TestSubscriptionLifecycle(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	s := NewSubscriptionService(unifiedSubs{}, multiServers{}, 0, unifiedNodes{})
	s.now = func() time.Time { return now }
	s.SetPublicURL("https://example.org/vpn/")
	for _, tc := range []struct {
		name                               string
		remaining, wantDays, adds, updates int
	}{
		{"initial", 0, 30, 1, 0}, {"active keeps remaining", 10, 40, 0, 1}, {"expired starts now", -1, 30, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &panelStub{}
			sub, err := s.PrepareSubscription(t.Context(), 42, 30)
			if err != nil {
				t.Fatal(err)
			}
			if sub.SubscriptionToken == "" || sub.SubscriptionURL != "https://example.org/vpn/subscription/"+sub.SubscriptionToken {
				t.Fatal("invalid unified URL")
			}
			if tc.remaining == 0 {
				p.lookup = panel.ErrClientNotFound
			} else {
				sub.IsActive = tc.remaining > 0
				sub.ExpiresAt = now.AddDate(0, 0, tc.remaining)
				sub.Renew(now, 30)
			}
			if !sub.IsActive || !sub.ExpiresAt.Equal(now.AddDate(0, 0, tc.wantDays)) {
				t.Fatal("incorrect expiry")
			}
			_, err = s.provision(t.Context(), p, model.Server{InboundIDs: []int{1}}, sub.ExpiresAt, &model.NodeClient{})
			if err != nil || p.adds != tc.adds || p.updates != tc.updates {
				t.Fatal("unexpected provisioning", err)
			}
		})
	}
}

func TestLookupFailureNeverCreatesAndRevocationNeedsNoInbound(t *testing.T) {
	s := &SubscriptionService{}
	for _, lookup := range []error{context.DeadlineExceeded, panel.ErrPermanent, errors.New("not found")} {
		p := &panelStub{lookup: lookup}
		if _, err := s.provision(t.Context(), p, model.Server{InboundIDs: []int{1}}, time.Time{}, &model.NodeClient{}); !errors.Is(err, lookup) || p.adds+p.updates != 0 {
			t.Fatal("unsafe lookup fallback")
		}
	}
	p := &panelStub{}
	for _, lookup := range []error{nil, panel.ErrClientNotFound} {
		p.lookup = lookup
		if _, err := s.provision(t.Context(), p, model.Server{}, time.Time{}, &model.NodeClient{Status: "revoking"}); err != nil {
			t.Fatal(err)
		}
	}
	if p.deletes != 1 {
		t.Fatal("non-idempotent deletion")
	}
}
