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

type unifiedSubs struct{ sub *model.Subscription }

func (u unifiedSubs) Create(context.Context, *model.Subscription) error { return nil }
func (u unifiedSubs) GetLatestByUserID(context.Context, int64) (*model.Subscription, error) {
	return u.sub, nil
}
func (u unifiedSubs) GetActiveByUserID(context.Context, int64) ([]model.Subscription, error) {
	return nil, nil
}
func (u unifiedSubs) GetExpired(context.Context, time.Time) ([]model.Subscription, error) {
	return nil, nil
}
func (u unifiedSubs) Update(context.Context, *model.Subscription) error            { return nil }
func (u unifiedSubs) GetActiveCount(context.Context, time.Time) (int64, error)     { return 0, nil }
func (u unifiedSubs) GetByID(context.Context, string) (*model.Subscription, error) { return u.sub, nil }
func (u unifiedSubs) GetByToken(_ context.Context, token string) (*model.Subscription, error) {
	if token != "secret" {
		return nil, repository.ErrNotFound
	}
	return u.sub, nil
}

type unifiedNodes struct{ nodes []model.NodeClient }

func (u unifiedNodes) Ensure(context.Context, *model.NodeClient) (*model.NodeClient, error) {
	return nil, nil
}
func (u unifiedNodes) GetBySubscription(context.Context, string) ([]model.NodeClient, error) {
	return u.nodes, nil
}
func (u unifiedNodes) GetPending(context.Context, int) ([]model.NodeClient, error)        { return nil, nil }
func (u unifiedNodes) UpdateSync(context.Context, *model.NodeClient, error, string) error { return nil }
func (u unifiedNodes) MarkRevoking(context.Context, string) error                         { return nil }

func TestUnifiedConfigurationsFiltersUnprovisionedAndInvalidURIs(t *testing.T) {
	s := NewSubscriptionService(unifiedSubs{sub: &model.Subscription{ID: "s"}}, multiServers{items: []model.Server{{ID: 1, IsActive: true}, {ID: 2}}}, nil, 2096, 0, unifiedNodes{nodes: []model.NodeClient{{ServerID: 2, Status: "provisioned", ConfigURI: "vless://uuid@disabled:443"}, {ServerID: 1, Status: "provisioned", ConfigURI: "vless://uuid@node.example:443?security=reality#Node"}, {ServerID: 1, Status: "retry", ConfigURI: "vless://bad@retry:443"}, {ServerID: 1, Status: "provisioned", ConfigURI: "not-a-uri"}}})
	got, err := s.UnifiedConfigurations(context.Background(), "secret")
	if err != nil || len(got) != 1 {
		t.Fatalf("configs=%v err=%v", got, err)
	}
	if _, err := s.UnifiedConfigurations(context.Background(), "other"); err == nil {
		t.Fatal("expected token authorization failure")
	}
}

type multiServers struct{ items []model.Server }

func (m multiServers) GetByID(_ context.Context, id int) (*model.Server, error) {
	for i := range m.items {
		if m.items[i].ID == id {
			return &m.items[i], nil
		}
	}
	return nil, repository.ErrNotFound
}
func (m multiServers) GetLeastLoaded(context.Context) (*model.Server, error) { return &m.items[0], nil }
func (m multiServers) GetAll(context.Context) ([]model.Server, error)        { return m.items, nil }

type mutableNodes struct{ records map[int]*model.NodeClient }

func (m *mutableNodes) Ensure(_ context.Context, n *model.NodeClient) (*model.NodeClient, error) {
	if x := m.records[n.ServerID]; x != nil {
		return x, nil
	}
	x := *n
	x.ID = string(rune('a' + n.ServerID))
	m.records[n.ServerID] = &x
	return &x, nil
}
func (m *mutableNodes) GetBySubscription(context.Context, string) ([]model.NodeClient, error) {
	return nil, nil
}
func (m *mutableNodes) GetPending(context.Context, int) ([]model.NodeClient, error) { return nil, nil }
func (m *mutableNodes) UpdateSync(_ context.Context, n *model.NodeClient, e error, uri string) error {
	if e != nil {
		n.Status = "retry"
	} else {
		n.Status = "provisioned"
		n.ConfigURI = uri
	}
	return nil
}
func (m *mutableNodes) MarkRevoking(context.Context, string) error { return nil }

type provisionPanel struct{ fail bool }

func (p provisionPanel) AddClientContext(context.Context, []int, string, string, string, int64, int64) error {
	if p.fail {
		return errors.New("offline")
	}
	return nil
}
func (p provisionPanel) GetClientContext(context.Context, string) (*panel.ClientInfo, error) {
	return nil, errors.New("not found")
}
func (p provisionPanel) UpdateClientContext(context.Context, string, int64, int64) error { return nil }
func (p provisionPanel) SyncClientInboundsContext(context.Context, string, []int) error  { return nil }
func (p provisionPanel) DeleteClientContext(context.Context, string) error               { return nil }
func (p provisionPanel) GetClientTrafficsContext(context.Context, string) (*panel.ClientTraffic, error) {
	return nil, nil
}
func (p provisionPanel) GetAllInboundsContext(context.Context) ([]panel.Inbound, error) {
	return nil, nil
}
func (p provisionPanel) GetInboundSettingsContext(context.Context, int) (*panel.InboundSettings, error) {
	return &panel.InboundSettings{ServerIP: "node", ServerPort: 443, PublicKey: "key", SNI: "sni", ShortID: "sid"}, nil
}
func TestMultiNodePartialProvisioningIsDurable(t *testing.T) {
	nodes := &mutableNodes{records: map[int]*model.NodeClient{}}
	s := NewSubscriptionService(unifiedSubs{sub: &model.Subscription{}}, multiServers{items: []model.Server{{ID: 1, Name: "ok", IsActive: true, InboundIDs: []int{1}}, {ID: 2, Name: "bad", IsActive: true, InboundIDs: []int{1}}}}, nil, 2096, 0, nodes)
	s.SetPanelFactory(func(server model.Server) PanelClient { return provisionPanel{fail: server.ID == 2} })
	err := s.SyncPaymentSubscription(context.Background(), &model.Subscription{ID: "subscription", PanelClientID: "client", ExpiresAt: time.Now().Add(time.Hour)}, true)
	if err == nil || nodes.records[1].Status != "provisioned" || nodes.records[2].Status != "retry" {
		t.Fatalf("err=%v records=%+v", err, nodes.records)
	}
}
