package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"vpn-bot/internal/client/panel"
	"vpn-bot/internal/model"
	"vpn-bot/internal/repository"
)

type ServerRepository interface {
	GetAll(context.Context) ([]model.Server, error)
	Locations(context.Context) ([]model.Server, error)
}
type PanelFactory func(model.Server) PanelClient
type PanelClient interface {
	AddClientContext(context.Context, []int, string, string, string, int64, int64) error
	GetClientContext(context.Context, string) (*panel.ClientInfo, error)
	UpdateClientContext(context.Context, string, *panel.ClientInfo, int64, int64) error
	SyncClientInboundsContext(context.Context, string, []int, []int) error
	DeleteClientContext(context.Context, string) error
	GetAllInboundsContext(context.Context) ([]panel.Inbound, error)
	GetInboundSettingsContext(context.Context, int) (*panel.InboundSettings, error)
}

type SubscriptionService struct {
	subs         repository.SubRepo
	servers      ServerRepository
	nodes        repository.NodeClientRepo
	now          func() time.Time
	trafficBytes int64
	master       *masterPanel
	panelFactory PanelFactory
	publicURL    string
}

func NewSubscriptionService(subs repository.SubRepo, servers ServerRepository, trafficGB int64, nodes repository.NodeClientRepo) *SubscriptionService {
	return &SubscriptionService{subs: subs, servers: servers, trafficBytes: trafficGB << 30, nodes: nodes, now: time.Now}
}
func (s *SubscriptionService) SetPanelFactory(f PanelFactory) { s.panelFactory = f }
func (s *SubscriptionService) SetPublicURL(base string)       { s.publicURL = strings.TrimRight(base, "/") }

// PrepareSubscription creates only database-safe identity data. The caller
// persists it transactionally before SyncPaymentSubscription contacts 3x-ui.
func (s *SubscriptionService) PrepareSubscription(ctx context.Context, user int64, days int) (*model.Subscription, error) {
	if days <= 0 {
		return nil, fmt.Errorf("prepare subscription: duration must be positive")
	}
	if s.publicURL == "" {
		return nil, errors.New("missing public subscription base URL")
	}
	now := s.now().UTC()
	token := uuid.NewString()
	id := uuid.NewString()
	return &model.Subscription{ID: id, UserTgID: user, ClientEmail: "sub_" + id, PanelClientID: uuid.NewString(), SubID: uuid.NewString(), SubscriptionToken: token, SubscriptionURL: s.publicURL + "/subscription/" + token, ExpiresAt: now.AddDate(0, 0, days), IsActive: true, Status: "active", TariffDays: days}, nil
}

// SyncPaymentSubscription performs the retryable, non-transactional panel
// side effect after payment application has committed.
func (s *SubscriptionService) SyncPaymentSubscription(ctx context.Context, sub *model.Subscription) error {
	servers, err := s.servers.GetAll(ctx)
	if err != nil {
		return err
	}
	eligible := 0
	var failures []error
	for _, server := range servers {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !server.IsActive {
			continue
		}
		eligible++
		n, err := s.nodes.Ensure(ctx, &model.NodeClient{SubscriptionID: sub.ID, ServerID: server.ID, ClientEmail: fmt.Sprintf("sub_%s_n%d", sub.ID, server.ID), PanelClientID: sub.PanelClientID})
		if err == nil {
			err = s.syncNode(ctx, sub.ExpiresAt, server, n)
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	if eligible == 0 {
		return errors.New("no active nodes")
	}
	return errors.Join(failures...)
}

func (s *SubscriptionService) syncNode(ctx context.Context, expiresAt time.Time, server model.Server, n *model.NodeClient) error {
	ok, err := s.nodes.Claim(ctx, n, expiresAt)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("node operation superseded or leased")
	}
	attempt, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var uri string
	if s.master != nil {
		if server.ID != s.master.id {
			err = panel.ErrPermanent
		} else {
			uri, err = s.provision(attempt, s.master.api, server, expiresAt, n)
		}
	} else {
		uri, err = s.provision(attempt, s.panelFactory(server), server, expiresAt, n)
	}
	var category error
	if errors.Is(err, panel.ErrPermanent) {
		category = errors.New("configuration")
	} else if err != nil {
		category = errors.New("transient")
	}
	return errors.Join(err, s.nodes.UpdateSync(ctx, n, category, uri))
}

func (s *SubscriptionService) provision(ctx context.Context, p PanelClient, server model.Server, expiresAt time.Time, n *model.NodeClient) (string, error) {
	info, err := p.GetClientContext(ctx, n.ClientEmail)
	missing := errors.Is(err, panel.ErrClientNotFound)
	if err != nil && !missing {
		return "", err
	}
	if !missing {
		// Never update or remove a different UUID under a reused email.
		id, _ := info.Client["id"].(string)
		if (s.master != nil && id == "") || (id != "" && id != n.PanelClientID) {
			return "", fmt.Errorf("%w: panel identity mismatch", panel.ErrPermanent)
		}
	}
	if n.Status == "revoking" {
		if missing {
			return "", nil
		}
		return "", p.DeleteClientContext(ctx, n.ClientEmail)
	}
	if s.master != nil {
		return s.master.deliver(ctx, n, info, missing, expiresAt.UnixMilli(), s.trafficBytes)
	}
	ids := server.InboundIDs
	if len(ids) == 0 {
		inbounds, err := p.GetAllInboundsContext(ctx)
		if err != nil {
			return "", err
		}
		ids = activeInboundIDs(inbounds)
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("%w: no active inbounds", panel.ErrPermanent)
	}
	expiry := expiresAt.UnixMilli()
	if missing {
		if err := p.AddClientContext(ctx, ids, n.ClientEmail, n.PanelClientID, "", expiry, s.trafficBytes); err != nil {
			return "", err
		}
	} else {
		if err := p.UpdateClientContext(ctx, n.ClientEmail, info, expiry, s.trafficBytes); err != nil {
			return "", err
		}
		if err := p.SyncClientInboundsContext(ctx, n.ClientEmail, info.InboundIDs, ids); err != nil {
			return "", err
		}
	}
	x, err := p.GetInboundSettingsContext(ctx, ids[0])
	if err != nil {
		return "", err
	}
	q := url.Values{"encryption": {"none"}, "security": {"reality"}, "sni": {x.SNI}, "pbk": {x.PublicKey}, "sid": {x.ShortID}, "type": {"tcp"}, "fp": {"chrome"}}
	return fmt.Sprintf("vless://%s@%s?%s#%s", url.PathEscape(n.PanelClientID), net.JoinHostPort(x.ServerIP, fmt.Sprint(x.ServerPort)), q.Encode(), url.QueryEscape(server.Name)), nil
}

func (s *SubscriptionService) ReconcilePending(ctx context.Context, limit int) (int, error) {
	pending, err := s.nodes.GetPending(ctx, limit)
	if err != nil {
		return 0, err
	}
	if len(pending) == 0 {
		return 0, s.nodes.RefreshApplications(ctx)
	}
	servers, err := s.servers.GetAll(ctx)
	if err != nil {
		return 0, err
	}
	byID := map[int]model.Server{}
	for _, v := range servers {
		byID[v.ID] = v
	}

	done := 0
	var failures []error
	for i := range pending {
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
		n := &pending[i].Client
		server, ok := byID[n.ServerID]
		if !ok {
			failures = append(failures, errors.New("server missing"))
			continue
		}
		if err := s.syncNode(ctx, pending[i].ExpiresAt, server, n); err != nil {
			failures = append(failures, err)
			continue
		}
		done++
	}
	return done, errors.Join(errors.Join(failures...), s.nodes.RefreshApplications(ctx))
}

func (s *SubscriptionService) SyncActiveSubscriptions(ctx context.Context) (int, error) {
	count, err := s.nodes.ScheduleMissing(ctx, 500)
	if s.master != nil {
		_, refresh := s.master.targets(ctx)
		err = errors.Join(err, refresh)
	}
	return count, err
}
func (s *SubscriptionService) DisableExpiredSubscriptions(ctx context.Context) (int, error) {
	return s.subs.ExpireDue(ctx, s.now().UTC(), 500)
}

// UnifiedConfigurations returns newline-delimited VLESS URIs. The opaque
// subscription token is the only credential accepted by the public endpoint.
func (s *SubscriptionService) UnifiedConfigurations(ctx context.Context, token string) ([]string, error) {
	sub, err := s.subs.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	nodes, err := s.nodes.GetBySubscription(ctx, sub.ID)
	if err != nil {
		return nil, err
	}
	servers, err := s.servers.Locations(ctx)
	if err != nil {
		return nil, err
	}
	enabled := map[int]bool{}
	for _, server := range servers {
		enabled[server.ID] = server.IsActive
	}
	out := make([]string, 0, len(nodes))
	seen := map[string]bool{}
	for _, n := range nodes {
		if !enabled[n.ServerID] {
			continue
		}
		for _, link := range s.links(n) {
			if !seen[link] {
				seen[link] = true
				out = append(out, link)
			}
		}
	}
	return out, nil
}

func (s *SubscriptionService) GetActiveCount(ctx context.Context) (int64, error) {
	return s.subs.GetActiveCount(ctx, s.now().UTC())
}
func activeInboundIDs(inbounds []panel.Inbound) []int {
	var ids []int
	for _, v := range inbounds {
		if v.Enable {
			ids = append(ids, v.ID)
		}
	}
	return ids
}
