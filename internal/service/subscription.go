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

var ErrNoActiveSubscription = errors.New("no active subscription")

type SubscriptionRepository interface {
	Create(context.Context, *model.Subscription) error
	GetLatestByUserID(context.Context, int64) (*model.Subscription, error)
	GetActiveByUserID(context.Context, int64) ([]model.Subscription, error)
	GetExpired(context.Context, time.Time) ([]model.Subscription, error)
	Update(context.Context, *model.Subscription) error
	GetActiveCount(context.Context, time.Time) (int64, error)
}

type ServerRepository interface {
	GetByID(context.Context, int) (*model.Server, error)
	GetLeastLoaded(context.Context) (*model.Server, error)
}

type allServersRepository interface {
	GetAll(context.Context) ([]model.Server, error)
}
type NodeClientRepository interface {
	Ensure(context.Context, *model.NodeClient) (*model.NodeClient, error)
	GetBySubscription(context.Context, string) ([]model.NodeClient, error)
	GetPending(context.Context, int) ([]model.NodeClient, error)
	UpdateSync(context.Context, *model.NodeClient, error, string) error
	MarkRevoking(context.Context, string) error
}
type PanelFactory func(model.Server) PanelClient
type tokenSubscriptionRepository interface {
	GetByToken(context.Context, string) (*model.Subscription, error)
}
type idSubscriptionRepository interface {
	GetByID(context.Context, string) (*model.Subscription, error)
}
type activeSubscriptionRepository interface {
	GetActiveAll(context.Context) ([]model.Subscription, error)
}

type PanelClient interface {
	AddClientContext(
		context.Context,
		[]int,
		string,
		string,
		string,
		int64,
		int64,
	) error

	GetClientContext(
		context.Context,
		string,
	) (*panel.ClientInfo, error)

	UpdateClientContext(
		context.Context,
		string,
		int64,
		int64,
	) error

	SyncClientInboundsContext(
		context.Context,
		string,
		[]int,
	) error

	DeleteClientContext(
		context.Context,
		string,
	) error

	GetClientTrafficsContext(
		context.Context,
		string,
	) (*panel.ClientTraffic, error)

	GetAllInboundsContext(
		context.Context,
	) ([]panel.Inbound, error)
}

type SubscriptionService struct {
	subs         SubscriptionRepository
	servers      ServerRepository
	panel        PanelClient
	now          func() time.Time
	subPort      int
	trafficBytes int64
	nodes        NodeClientRepository
	panelFactory PanelFactory
	publicURL    string
}

func NewSubscriptionService(
	subs SubscriptionRepository,
	servers ServerRepository,
	panelClient PanelClient,
	subPort int,
	trafficGB int64, nodeRepos ...NodeClientRepository,
) *SubscriptionService {
	var trafficBytes int64

	if trafficGB > 0 {
		trafficBytes = trafficGB * 1024 * 1024 * 1024
	}

	s := &SubscriptionService{
		subs:         subs,
		servers:      servers,
		panel:        panelClient,
		now:          time.Now,
		subPort:      subPort,
		trafficBytes: trafficBytes,
	}
	if len(nodeRepos) > 0 {
		s.nodes = nodeRepos[0]
	}
	return s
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
func (s *SubscriptionService) SyncPaymentSubscription(ctx context.Context, sub *model.Subscription, create bool) error {
	if s.nodes != nil {
		return s.syncAllNodes(ctx, sub)
	}
	inbounds, err := s.panel.GetAllInboundsContext(ctx)
	if err != nil {
		return fmt.Errorf("sync subscription: get inbounds: %w", err)
	}
	ids := activeInboundIDs(inbounds)
	if len(ids) == 0 {
		return fmt.Errorf("sync subscription: no active inbounds")
	}
	if create {
		if err := s.panel.AddClientContext(ctx, ids, sub.ClientEmail, sub.PanelClientID, sub.SubID, sub.ExpiresAt.UnixMilli(), s.trafficBytes); err != nil {
			return fmt.Errorf("sync subscription: add panel client: %w", err)
		}
		return nil
	}
	if _, err := s.panel.GetClientContext(ctx, sub.ClientEmail); err != nil {
		return fmt.Errorf("sync subscription: get panel client: %w", err)
	}
	if err := s.panel.UpdateClientContext(ctx, sub.ClientEmail, sub.ExpiresAt.UnixMilli(), s.trafficBytes); err != nil {
		return fmt.Errorf("sync subscription: update panel client: %w", err)
	}
	if err := s.panel.SyncClientInboundsContext(ctx, sub.ClientEmail, ids); err != nil {
		return fmt.Errorf("sync subscription: sync inbounds: %w", err)
	}
	return nil
}

// syncAllNodes provisions every active server independently. A failed node is
// persisted as retry while successful nodes remain usable.
func (s *SubscriptionService) syncAllNodes(ctx context.Context, sub *model.Subscription) error {
	all, ok := s.servers.(allServersRepository)
	if !ok {
		return fmt.Errorf("sync nodes: server repository does not list servers")
	}
	servers, err := all.GetAll(ctx)
	if err != nil {
		return fmt.Errorf("sync nodes: list servers: %w", err)
	}
	eligible := 0
	var failures []string
	for _, server := range servers {
		if !server.IsActive {
			continue
		}
		eligible++
		n := &model.NodeClient{SubscriptionID: sub.ID, ServerID: server.ID, ClientEmail: fmt.Sprintf("sub_%s_n%d", sub.ID[:8], server.ID), PanelClientID: sub.PanelClientID}
		if n.PanelClientID == "" {
			n.PanelClientID = uuid.NewString()
		}
		stored, err := s.nodes.Ensure(ctx, n)
		if err != nil {
			failures = append(failures, server.Name+": record")
			continue
		}
		err = s.syncNode(ctx, sub, server, stored)
		if err != nil {
			failures = append(failures, server.Name+": "+err.Error())
		}
	}
	if eligible == 0 {
		return errors.New("no active nodes")
	}
	if len(failures) > 0 {
		return fmt.Errorf("sync nodes: %s", strings.Join(failures, "; "))
	}
	return nil
}

func (s *SubscriptionService) syncNode(ctx context.Context, sub *model.Subscription, server model.Server, n *model.NodeClient) error {
	p := s.panel
	if s.panelFactory != nil {
		p = s.panelFactory(server)
	}
	if p == nil {
		return fmt.Errorf("panel client unavailable")
	}
	ids := server.InboundIDs
	if len(ids) == 0 {
		inbounds, err := p.GetAllInboundsContext(ctx)
		if err != nil {
			_ = s.nodes.UpdateSync(ctx, n, err, "")
			return err
		}
		ids = activeInboundIDs(inbounds)
	}
	if len(ids) == 0 {
		err := fmt.Errorf("no configured active inbounds")
		_ = s.nodes.UpdateSync(ctx, n, err, "")
		return err
	}
	if n.Status == "revoking" {
		err := p.DeleteClientContext(ctx, n.ClientEmail)
		_ = s.nodes.UpdateSync(ctx, n, err, "")
		return err
	}
	// An uncertain previous add is reconciled by looking up the deterministic email.
	if _, err := p.GetClientContext(ctx, n.ClientEmail); err != nil {
		err = p.AddClientContext(ctx, ids, n.ClientEmail, n.PanelClientID, "", sub.ExpiresAt.UnixMilli(), s.trafficBytes)
		if err != nil {
			_ = s.nodes.UpdateSync(ctx, n, err, "")
			return err
		}
	} else if err = p.UpdateClientContext(ctx, n.ClientEmail, sub.ExpiresAt.UnixMilli(), s.trafficBytes); err != nil {
		_ = s.nodes.UpdateSync(ctx, n, err, "")
		return err
	}
	if err := p.SyncClientInboundsContext(ctx, n.ClientEmail, ids); err != nil {
		_ = s.nodes.UpdateSync(ctx, n, err, "")
		return err
	}
	uri, err := s.nodeURI(ctx, p, server, n, ids[0])
	if err != nil {
		_ = s.nodes.UpdateSync(ctx, n, err, "")
		return err
	}
	return s.nodes.UpdateSync(ctx, n, nil, uri)
}
func (s *SubscriptionService) nodeURI(ctx context.Context, p PanelClient, server model.Server, n *model.NodeClient, inbound int) (string, error) {
	settings, ok := p.(interface {
		GetInboundSettingsContext(context.Context, int) (*panel.InboundSettings, error)
	})
	if !ok {
		return "", fmt.Errorf("panel does not expose inbound settings")
	}
	x, err := settings.GetInboundSettingsContext(ctx, inbound)
	if err != nil {
		return "", err
	}
	q := url.Values{"encryption": {"none"}, "security": {"reality"}, "sni": {x.SNI}, "pbk": {x.PublicKey}, "sid": {x.ShortID}, "type": {"tcp"}, "fp": {"chrome"}}
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s", url.PathEscape(n.PanelClientID), x.ServerIP, x.ServerPort, q.Encode(), url.QueryEscape(server.Name)), nil
}

// ReconcilePending safely retries failed provisioning/revocation work.
func (s *SubscriptionService) ReconcilePending(ctx context.Context, limit int) (int, error) {
	if s.nodes == nil {
		return 0, nil
	}
	lookup, ok := s.subs.(idSubscriptionRepository)
	if !ok {
		return 0, fmt.Errorf("subscription repository does not support ID lookup")
	}
	pending, err := s.nodes.GetPending(ctx, limit)
	if err != nil {
		return 0, err
	}
	done := 0
	var failures []string
	for i := range pending {
		n := &pending[i]
		sub, err := lookup.GetByID(ctx, n.SubscriptionID)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		server, err := s.servers.GetByID(ctx, n.ServerID)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		if err = s.syncNode(ctx, sub, *server, n); err != nil {
			failures = append(failures, err.Error())
			continue
		}
		done++
	}
	if len(failures) > 0 {
		return done, fmt.Errorf("reconcile node clients: %s", strings.Join(failures, "; "))
	}
	return done, nil
}

// SyncActiveSubscriptions creates pending node-client records for newly active
// servers, so enabling a node eventually grants all current entitlements.
func (s *SubscriptionService) SyncActiveSubscriptions(ctx context.Context) (int, error) {
	if s.nodes == nil {
		return 0, nil
	}
	all, ok := s.subs.(activeSubscriptionRepository)
	if !ok {
		return 0, fmt.Errorf("subscription repository does not list active subscriptions")
	}
	subs, err := all.GetActiveAll(ctx)
	if err != nil {
		return 0, err
	}
	done := 0
	var failures []string
	for i := range subs {
		if err := s.syncAllNodes(ctx, &subs[i]); err != nil {
			failures = append(failures, err.Error())
		} else {
			done++
		}
	}
	if len(failures) > 0 {
		return done, fmt.Errorf("sync active subscriptions: %s", strings.Join(failures, "; "))
	}
	return done, nil
}

// UnifiedConfigurations returns newline-delimited VLESS URIs. The opaque
// subscription token is the only credential accepted by the public endpoint.
func (s *SubscriptionService) UnifiedConfigurations(ctx context.Context, token string) ([]string, error) {
	if s.nodes == nil {
		return nil, fmt.Errorf("unified subscriptions are not configured")
	}
	lookup, ok := s.subs.(tokenSubscriptionRepository)
	if !ok {
		return nil, fmt.Errorf("subscription repository does not support token lookup")
	}
	sub, err := lookup.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	nodes, err := s.nodes.GetBySubscription(ctx, sub.ID)
	if err != nil {
		return nil, err
	}
	all, ok := s.servers.(allServersRepository)
	if !ok {
		return nil, errors.New("server list unavailable")
	}
	servers, err := all.GetAll(ctx)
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
		if !enabled[n.ServerID] || !usable(n) {
			continue
		}
		if !seen[n.ConfigURI] {
			seen[n.ConfigURI] = true
			out = append(out, n.ConfigURI)
		}
	}
	return out, nil
}

// ============================================================
// CREATE / RENEW SUBSCRIPTION
// ============================================================
func (s *SubscriptionService) CreateSubscription(
	c context.Context,
	user int64,
	days int,
) (string, error) {
	if days <= 0 {
		return "", fmt.Errorf(
			"create subscription: duration must be positive",
		)
	}

	now := s.now().UTC()

	old, err := s.subs.GetLatestByUserID(c, user)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return "", fmt.Errorf("create subscription: get existing subscription: %w", err)
	}

	// ========================================================
	// EXISTING SUBSCRIPTION
	// ========================================================

	if err == nil {
		base := old.ExpiresAt

		// Если подписка уже закончилась —
		// продлеваем от текущего момента.
		if base.Before(now) {
			base = now
		}

		newExpiry := base.AddDate(0, 0, days)

		inbounds, err := s.panel.GetAllInboundsContext(c)
		if err != nil {
			return "", fmt.Errorf(
				"renew subscription: get inbounds: %w",
				err,
			)
		}

		inboundIDs := activeInboundIDs(inbounds)

		if len(inboundIDs) == 0 {
			return "", fmt.Errorf(
				"renew subscription: no active inbounds",
			)
		}

		// Проверяем, существует ли клиент в 3x-ui.
		_, panelErr := s.panel.GetClientContext(
			c,
			old.ClientEmail,
		)

		if panelErr != nil {
			// A transport/authorization error is not evidence that the client is
			// absent. Recreating in that case can create duplicate credentials.
			return "", fmt.Errorf("renew subscription: get panel client: %w", panelErr)
		} else {
			// Клиент существует — просто обновляем срок.
			if err := s.panel.UpdateClientContext(
				c,
				old.ClientEmail,
				newExpiry.UnixMilli(),
				s.trafficBytes,
			); err != nil {
				return "", fmt.Errorf(
					"renew subscription: update panel client: %w",
					err,
				)
			}

			// Синхронизируем актуальные inbound'ы.
			if err := s.panel.SyncClientInboundsContext(
				c,
				old.ClientEmail,
				inboundIDs,
			); err != nil {
				return "", fmt.Errorf(
					"renew subscription: sync inbounds: %w",
					err,
				)
			}
		}

		// В любом случае подписка снова активна.
		old.ExpiresAt = newExpiry
		old.IsActive = true

		if err := s.subs.Update(c, old); err != nil {
			return "", fmt.Errorf(
				"renew subscription: update database: %w",
				err,
			)
		}

		return old.SubscriptionURL, nil
	}

	// ========================================================
	// NEW SUBSCRIPTION
	// ========================================================

	server, err := s.servers.GetLeastLoaded(c)
	if err != nil {
		return "", fmt.Errorf(
			"create subscription: get server: %w",
			err,
		)
	}

	inbounds, err := s.panel.GetAllInboundsContext(c)
	if err != nil {
		return "", fmt.Errorf(
			"create subscription: get inbounds: %w",
			err,
		)
	}

	inboundIDs := activeInboundIDs(inbounds)

	if len(inboundIDs) == 0 {
		return "", fmt.Errorf(
			"create subscription: no active inbounds",
		)
	}

	clientID := uuid.NewString()
	subID := uuid.NewString()

	email := fmt.Sprintf(
		"sub_%d_%d",
		user,
		now.UnixNano(),
	)

	expiry := now.AddDate(0, 0, days)

	subscriptionURL, err := BuildSubscriptionURL(
		server.PanelURL,
		s.subPort,
		subID,
	)
	if err != nil {
		return "", fmt.Errorf(
			"create subscription: build URL: %w",
			err,
		)
	}

	if err := s.panel.AddClientContext(
		c,
		inboundIDs,
		email,
		clientID,
		subID,
		expiry.UnixMilli(),
		s.trafficBytes,
	); err != nil {
		return "", fmt.Errorf(
			"create subscription: add panel client: %w",
			err,
		)
	}

	sub := &model.Subscription{
		ID:              uuid.NewString(),
		UserTgID:        user,
		ServerID:        server.ID,
		ClientEmail:     email,
		PanelClientID:   clientID,
		SubID:           subID,
		SubscriptionURL: subscriptionURL,
		ExpiresAt:       expiry,
		IsActive:        true,
	}

	if err := s.subs.Create(c, sub); err != nil {
		_ = s.panel.DeleteClientContext(c, email)

		return "", fmt.Errorf(
			"create subscription: save subscription: %w",
			err,
		)
	}

	return subscriptionURL, nil
}

// ============================================================
// GET ACTIVE SUBSCRIPTION
// ============================================================

func (s *SubscriptionService) GetActiveSubscription(
	c context.Context,
	user int64,
) (*model.Subscription, *panel.ClientTraffic, error) {
	subscriptions, err := s.subs.GetActiveByUserID(c, user)
	if err != nil {
		return nil, nil, fmt.Errorf(
			"get active subscription: %w",
			err,
		)
	}

	if len(subscriptions) == 0 {
		return nil, nil, ErrNoActiveSubscription
	}

	sub := subscriptions[0]
	if s.nodes != nil {
		return &sub, nil, nil
	}

	traffic, err := s.panel.GetClientTrafficsContext(
		c,
		sub.ClientEmail,
	)
	if err != nil {
		return nil, nil, fmt.Errorf(
			"get active subscription traffic: %w",
			err,
		)
	}

	if traffic.ExpiryTime > 0 {
		sub.ExpiresAt = time.UnixMilli(traffic.ExpiryTime)
	}

	return &sub, traffic, nil
}

// ============================================================
// DISABLE EXPIRED
// ============================================================

func (s *SubscriptionService) DisableExpiredSubscriptions(
	c context.Context,
) (int, error) {
	expired, err := s.subs.GetExpired(
		c,
		s.now(),
	)
	if err != nil {
		return 0, fmt.Errorf(
			"disable expired subscriptions: %w",
			err,
		)
	}

	count := 0
	if s.nodes != nil {
		for i := range expired {
			sub := &expired[i]
			if err := s.nodes.MarkRevoking(c, sub.ID); err != nil {
				return count, fmt.Errorf("disable expired subscriptions: mark node clients: %w", err)
			}
			sub.IsActive = false
			sub.Status = "expired"
			if err := s.subs.Update(c, sub); err != nil {
				return count, err
			}
			count++
		}
		if _, err := s.ReconcilePending(c, 100); err != nil {
			return count, err
		}
		return count, nil
	}

	for i := range expired {
		sub := &expired[i]

		if err := s.panel.DeleteClientContext(
			c,
			sub.ClientEmail,
		); err != nil {
			return count, fmt.Errorf(
				"disable expired subscriptions: delete panel client %s: %w",
				sub.ClientEmail,
				err,
			)
		}

		sub.IsActive = false

		if err := s.subs.Update(
			c,
			sub,
		); err != nil {
			return count, fmt.Errorf(
				"disable expired subscriptions: update database: %w",
				err,
			)
		}

		count++
	}

	return count, nil
}

// Legacy panel fields remain on subscriptions for migration compatibility.
// Node clients are the authoritative per-server access records.

// ============================================================
// ACTIVE COUNT
// ============================================================

func (s *SubscriptionService) GetActiveCount(
	c context.Context,
) (int64, error) {
	return s.subs.GetActiveCount(
		c,
		s.now(),
	)
}

// ============================================================
// HELPERS
// ============================================================

func activeInboundIDs(
	inbounds []panel.Inbound,
) []int {
	ids := make(
		[]int,
		0,
		len(inbounds),
	)

	for _, inbound := range inbounds {
		if inbound.Enable {
			ids = append(
				ids,
				inbound.ID,
			)
		}
	}

	return ids
}

func BuildSubscriptionURL(
	panelURL string,
	port int,
	subID string,
) (string, error) {
	u, err := url.Parse(panelURL)
	if err != nil {
		return "", fmt.Errorf(
			"parse panel URL: %w",
			err,
		)
	}

	if u.Hostname() == "" {
		return "", fmt.Errorf(
			"panel URL has no hostname",
		)
	}

	host := net.JoinHostPort(
		u.Hostname(),
		fmt.Sprint(port),
	)

	return fmt.Sprintf(
		"http://%s/sub/%s",
		host,
		url.PathEscape(subID),
	), nil
}
