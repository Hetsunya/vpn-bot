package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"vpn-bot/internal/client/panel"
	"vpn-bot/internal/model"
)

// In native mode the existing server and its leased job identify the controller.
// Only 3x-ui knows remote credentials and distributes clients.
type masterPanel struct {
	id        int
	api       *panel.Client
	feed      string
	local     []int
	mu        sync.RWMutex
	catalog   []panel.Target
	refreshed time.Time
}

func (s *SubscriptionService) EnableMaster(servers []model.Server, feed string) error {
	if len(servers) != 1 || !servers[0].IsActive || len(servers[0].InboundIDs) == 0 {
		return errors.New("MASTER_SUB_URL requires exactly one active controller record with explicit local inbound IDs")
	}
	v := servers[0]
	a, err := url.Parse(v.PanelURL)
	b, other := url.Parse(feed)
	if err != nil || other != nil || a.Scheme != "https" || b.Scheme != "https" || a.Hostname() == "" || !strings.EqualFold(a.Hostname(), b.Hostname()) {
		return errors.New("MASTER_SUB_URL must match the HTTPS controller hostname")
	}
	s.master = &masterPanel{id: v.ID, api: panel.NewClient(v.PanelURL, v.PanelUsername, v.PanelPassword), feed: feed, local: v.InboundIDs}
	return nil
}

// Share one immutable snapshot per worker pass. Failed refreshes leave the last
// display catalog intact, but cannot trigger writes using stale membership.
func (m *masterPanel) targets(ctx context.Context) ([]panel.Target, error) {
	m.mu.RLock()
	targets, last := m.catalog, m.refreshed
	m.mu.RUnlock()
	if time.Since(last) < time.Minute {
		return targets, nil
	}
	targets, err := m.api.Targets(ctx, m.local)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.catalog, m.refreshed = targets, time.Now()
	m.mu.Unlock()
	return targets, nil
}

func (m *masterPanel) deliver(ctx context.Context, n *model.NodeClient, info *panel.ClientInfo, missing bool, expiry, total int64) (string, error) {
	targets, err := m.targets(ctx)
	if err != nil {
		return "", err
	}
	ids := make([]int, len(targets))
	for i, v := range targets {
		ids[i] = v.ID
	}
	email := n.ClientEmail
	if missing {
		err = m.api.AddClientContext(ctx, ids, email, n.PanelClientID, uuid.NewString(), expiry, total)
	} else {
		needsID := info.Client["subId"] == "" || info.Client["subId"] == nil
		if needsID {
			info.Client["subId"] = uuid.NewString()
		}
		if needsID || !matchesGrant(info.Client, expiry, total) {
			if err := m.api.UpdateClientContext(ctx, email, info, expiry, total); err != nil {
				return "", err
			}
		}
		err = m.api.SyncClientInboundsContext(ctx, email, info.InboundIDs, ids)
	}
	if err != nil {
		return "", err
	}
	current, err := m.api.GetClientContext(ctx, email)
	if err != nil {
		return "", err
	}
	client := current.Client
	if client["id"] != n.PanelClientID || !matchesGrant(client, expiry, total) || len(current.InboundIDs) != len(ids) {
		return "", errors.New("master client readback mismatch")
	}
	for _, id := range ids {
		if !slices.Contains(current.InboundIDs, id) {
			return "", errors.New("master binding pending")
		}
	}
	subID, _ := client["subId"].(string)
	return m.api.Feed(ctx, m.feed, subID, n.PanelClientID, targets)
}

func matchesGrant(client map[string]any, expiry, total int64) bool {
	return client["enable"] == true && fmt.Sprint(client["expiryTime"]) == strconv.FormatInt(expiry, 10) && fmt.Sprint(client["totalGB"]) == strconv.FormatInt(total, 10)
}

// A transient master outage must not empty an existing, active user's feed.
// Both callers check entitlement and server state before using this snapshot.
func (s *SubscriptionService) links(n model.NodeClient) []string {
	native := s.master != nil
	if native && n.ServerID != s.master.id {
		return nil
	}
	lastGood := native && n.Status == "retry" && n.LastSyncError == "transient" && n.ProvisionedAt != nil && n.RevokedAt == nil
	if n.Status != "provisioned" && !lastGood {
		return nil
	}
	lines := strings.Split(n.ConfigURI, "\n")
	if !native && len(lines) != 1 {
		return nil
	}
	for _, line := range lines {
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "vless" || u.User == nil || u.User.Username() == "" || u.Hostname() == "" || (native && u.User.String() != n.PanelClientID) {
			return nil
		}
	}
	return lines
}

func (m *masterPanel) locations(links []string) []Location {
	m.mu.RLock()
	targets := m.catalog
	m.mu.RUnlock()
	out := make([]Location, len(targets))
	for i, t := range targets {
		out[i].Name = t.Name
	}
	for _, link := range links {
		u, _ := url.Parse(link) // validated by links
		key := u.Query().Get("pbk")
		i := slices.IndexFunc(targets, func(t panel.Target) bool { return t.Key == key })
		if i >= 0 {
			out[i].Ready = true
		} else if len(targets) == 0 {
			out = append(out, Location{Name: u.Fragment, Ready: true})
		}
	}
	return out
}
