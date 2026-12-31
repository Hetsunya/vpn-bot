package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"vpn-bot/internal/client/panel"
	"vpn-bot/internal/model"
	"vpn-bot/internal/repository"
)

type masterPanel struct {
	id          int
	api         *panel.Client
	feed        string
	local       []int
	policy      panel.Publication
	fingerprint string
	mu          sync.Mutex
	catalog     []panel.Target
	refreshed   time.Time
}

func (s *SubscriptionService) EnableMaster(servers []model.Server, feed, mode, raw string) error {
	if len(servers) != 1 || !servers[0].IsActive {
		return errors.New("exactly one active encrypted controller row required")
	}
	v := servers[0]
	valid := func(u *url.URL) bool {
		return u != nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && !strings.Contains(u.Path, "..")
	}
	a, err := url.Parse(v.PanelURL)
	b, other := url.Parse(feed)
	if err != nil || other != nil || !valid(a) || !valid(b) || strings.Trim(b.Path, "/") == "" || !strings.EqualFold(a.Hostname(), b.Hostname()) || v.PanelUsername == "" || v.PanelPassword == "" {
		return errors.New("configure encrypted master login and matching private HTTPS MASTER_SUB_URL prefix")
	}
	validTopology := mode == "combined" && len(v.InboundIDs) > 0 || mode == "remote-only" && len(v.InboundIDs) == 0
	if !validTopology {
		return errors.New("MASTER_TOPOLOGY and controller local IDs disagree")
	}
	p, err := panel.ParsePublication(raw)
	if err != nil {
		return err
	}
	for i, id := range v.InboundIDs {
		if p[id].Host == "" || slices.Contains(v.InboundIDs[:i], id) {
			return errors.New("approve each distinct local ID in MASTER_TARGETS")
		}
	}
	s.master = &masterPanel{id: v.ID, feed: feed, local: v.InboundIDs, policy: p, api: panel.NewClient(v.PanelURL, v.PanelUsername, v.PanelPassword), fingerprint: fmt.Sprintf("%x", sha256.Sum256([]byte(mode+"|"+raw+"|"+v.PanelURL+"|"+feed+fmt.Sprint(v.InboundIDs))))}
	return nil
}
func (m *masterPanel) targets(ctx context.Context) ([]panel.Target, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Since(m.refreshed) < time.Minute {
		return m.catalog, nil
	}
	targets, err := m.api.Targets(ctx, m.local, m.policy)
	if err != nil {
		return nil, err
	}
	m.catalog, m.refreshed = targets, time.Now()
	return targets, nil
}
func matchesGrant(c map[string]any, expiry int64) bool {
	if c["enable"] != true || fmt.Sprint(c["expiryTime"]) != fmt.Sprint(expiry) || fmt.Sprint(c["totalGB"]) != "0" {
		return false
	}
	for _, k := range []string{"reset", "resetDay", "resetWeekday", "limitIp", "limitHwid"} {
		if c[k] != nil && fmt.Sprint(c[k]) != "0" {
			return false
		}
	}
	return c["trafficReset"] == nil || c["trafficReset"] == "" || c["trafficReset"] == "never"
}
func (s *SubscriptionService) deliver(ctx context.Context, j *repository.Job) (string, error) {
	m := s.master
	if m == nil || m.id != j.ServerID {
		return "", panel.ErrPermanent
	}
	targets, err := m.targets(ctx)
	if err != nil {
		return "", err
	}
	current := func() error { return s.jobs.Current(ctx, j) }
	info, err := m.api.GetClientContext(ctx, j.Email)
	missing := errors.Is(err, panel.ErrClientNotFound)
	if err != nil && !missing {
		return "", err
	}
	if !missing && info.Client["id"] != j.UUID {
		return "", fmt.Errorf("%w: identity mismatch", panel.ErrPermanent)
	}
	// Keep the observed private subId across expiry and restoration. The historical
	// subscriptions.sub_id column was generated independently and is not authoritative.
	native := ""
	if !missing {
		native, _ = info.Client["subId"].(string)
	}
	if native != "" && j.NativeID != "" && native != j.NativeID {
		return "", panel.ErrPermanent
	}
	if native == "" {
		native = j.NativeID
	}
	if native == "" {
		native = uuid.NewString()
	}
	if j.NativeID == "" {
		if err = s.jobs.Remember(ctx, j, native); err != nil {
			return "", err
		}
	}
	if j.Remove {
		if missing {
			return "", nil
		}
		if err = current(); err != nil {
			return "", err
		}
		if err = m.api.DeleteClientContext(ctx, j.Email); err != nil {
			return "", err
		}
		_, err = m.api.GetClientContext(ctx, j.Email)
		if errors.Is(err, panel.ErrClientNotFound) {
			return "", nil
		}
		if err == nil {
			err = errors.New("deletion not yet confirmed")
		}
		return "", err
	}
	ids := make([]int, len(targets))
	for i, v := range targets {
		ids[i] = v.ID
	}
	expiry := j.Expiry.UnixMilli()
	if !missing {
		// Removing an existing binding requires an explicit operator intervention.
		for _, id := range info.InboundIDs {
			if !slices.Contains(ids, id) {
				return "", fmt.Errorf("%w: unexpected binding", panel.ErrPermanent)
			}
		}
		if info.Client["subId"] != native || !matchesGrant(info.Client, expiry) {
			if err = current(); err != nil {
				return "", err
			}
			info.Client["subId"] = native
			if err = m.api.UpdateClientContext(ctx, j.Email, info, expiry, 0); err != nil {
				return "", err
			}
		}
		if err = current(); err != nil {
			return "", err
		}
		err = m.api.SyncClientInboundsContext(ctx, j.Email, info.InboundIDs, ids)
	} else {
		if err = current(); err != nil {
			return "", err
		}
		err = m.api.AddClientContext(ctx, ids, j.Email, j.UUID, native, expiry, 0)
	}
	if err != nil {
		return "", err
	}
	got, err := m.api.GetClientContext(ctx, j.Email)
	if err != nil {
		return "", err
	}
	if got.Client["id"] != j.UUID || got.Client["subId"] != native || !matchesGrant(got.Client, expiry) || len(got.InboundIDs) != len(ids) {
		return "", panel.ErrPermanent
	}
	for _, id := range ids {
		if !slices.Contains(got.InboundIDs, id) {
			return "", panel.ErrPermanent
		}
	}
	return m.api.Feed(ctx, m.feed, native, j.UUID, targets)
}
