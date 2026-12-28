package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"vpn-bot/internal/client/panel"
	"vpn-bot/internal/model"
	"vpn-bot/internal/repository"
)

type subMemoryRepo struct {
	sub              *model.Subscription
	creates, updates int
	err, latestErr   error
}

func (r *subMemoryRepo) Create(_ context.Context, s *model.Subscription) error {
	r.creates++
	if r.err != nil {
		return r.err
	}
	r.sub = s
	return nil
}
func (r *subMemoryRepo) GetLatestByUserID(context.Context, int64) (*model.Subscription, error) {
	if r.latestErr != nil {
		return nil, r.latestErr
	}
	if r.sub == nil {
		return nil, repository.ErrNotFound
	}
	q := *r.sub
	return &q, nil
}

func TestCreateSubscriptionDoesNotTreatRepositoryFailureAsNoSubscription(t *testing.T) {
	r := &subMemoryRepo{latestErr: errors.New("database unavailable")}
	p := &panelStub{}
	s := NewSubscriptionService(r, oneServer{}, p, 2096, 0)
	if _, err := s.CreateSubscription(context.Background(), 1, 30); err == nil {
		t.Fatal("expected repository error")
	}
	if p.adds != 0 || r.creates != 0 {
		t.Fatalf("unexpected provisioning adds=%d creates=%d", p.adds, r.creates)
	}
}
func (r *subMemoryRepo) GetActiveByUserID(context.Context, int64) ([]model.Subscription, error) {
	return nil, nil
}
func (r *subMemoryRepo) GetExpired(context.Context, time.Time) ([]model.Subscription, error) {
	return nil, nil
}
func (r *subMemoryRepo) Update(_ context.Context, s *model.Subscription) error {
	r.updates++
	if r.err != nil {
		return r.err
	}
	r.sub = s
	return nil
}
func (r *subMemoryRepo) GetActiveCount(context.Context, time.Time) (int64, error) { return 0, nil }

type oneServer struct{}

func (oneServer) GetByID(context.Context, int) (*model.Server, error) {
	return nil, errors.New("unused")
}
func (oneServer) GetLeastLoaded(context.Context) (*model.Server, error) {
	return &model.Server{ID: 1, PanelURL: "https://node.example"}, nil
}

type panelStub struct {
	adds, updates, syncs int
	clientErr            error
}

func (p *panelStub) AddClientContext(context.Context, []int, string, string, string, int64, int64) error {
	p.adds++
	return nil
}
func (p *panelStub) GetClientContext(context.Context, string) (*panel.ClientInfo, error) {
	if p.clientErr != nil {
		return nil, p.clientErr
	}
	return &panel.ClientInfo{Client: map[string]interface{}{}, InboundIDs: []int{1}}, nil
}
func (p *panelStub) UpdateClientContext(context.Context, string, int64, int64) error {
	p.updates++
	return nil
}
func (p *panelStub) SyncClientInboundsContext(context.Context, string, []int) error {
	p.syncs++
	return nil
}
func (p *panelStub) DeleteClientContext(context.Context, string) error { return nil }
func (p *panelStub) GetClientTrafficsContext(context.Context, string) (*panel.ClientTraffic, error) {
	return nil, nil
}
func (p *panelStub) GetAllInboundsContext(context.Context) ([]panel.Inbound, error) {
	return []panel.Inbound{{ID: 1, Enable: true}}, nil
}

func TestBuildSubscriptionURL(t *testing.T) {
	got, err := BuildSubscriptionURL("https://77.110.97.23:2053/panel", 2096, "sub-id")
	if err != nil {
		t.Fatal(err)
	}
	if got != "http://77.110.97.23:2096/sub/sub-id" {
		t.Fatalf("got %q", got)
	}
}

func TestCreateSubscriptionLifecycle(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cases := []struct {
		name                   string
		existing               *model.Subscription
		wantExpiry             time.Time
		adds, updates, creates int
	}{
		{"initial", nil, now.AddDate(0, 0, 30), 1, 0, 1},
		{"active keeps remaining", &model.Subscription{ID: "s", UserTgID: 1, ClientEmail: "e", ExpiresAt: now.Add(10 * 24 * time.Hour), IsActive: true}, now.Add(40 * 24 * time.Hour), 0, 1, 0},
		{"expired starts now", &model.Subscription{ID: "s", UserTgID: 1, ClientEmail: "e", ExpiresAt: now.Add(-time.Hour), IsActive: false}, now.AddDate(0, 0, 30), 0, 1, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &subMemoryRepo{sub: tc.existing}
			p := &panelStub{}
			s := NewSubscriptionService(r, oneServer{}, p, 2096, 0)
			s.now = func() time.Time { return now }
			if _, err := s.CreateSubscription(context.Background(), 1, 30); err != nil {
				t.Fatal(err)
			}
			if !r.sub.ExpiresAt.Equal(tc.wantExpiry) || !r.sub.IsActive {
				t.Fatalf("sub=%+v want expiry=%s", r.sub, tc.wantExpiry)
			}
			if p.adds != tc.adds || p.updates != tc.updates || r.creates != tc.creates {
				t.Fatalf("adds=%d updates=%d creates=%d", p.adds, p.updates, r.creates)
			}
		})
	}
}
