package service

import (
	"context"
	"errors"
	"net/url"
	"time"
	"vpn-bot/internal/model"
	"vpn-bot/internal/repository"
)

type Location struct {
	Name  string
	Ready bool
}
type Access struct {
	Active, Expired, Retry bool
	Until                  time.Time
	URL                    string
	Ready                  int
	Locations              []Location
	TrafficGB              int64
}

func usable(n model.NodeClient) bool {
	if n.Status != "provisioned" {
		return false
	}
	u, err := url.Parse(n.ConfigURI)
	return err == nil && u.Scheme == "vless" && u.User != nil && u.User.Username() != "" && u.Hostname() != ""
}

// Access reads the same persisted provisioning state as the subscription endpoint.
// It never requires the panel to be online and exposes only public node names.
func (s *SubscriptionService) Access(ctx context.Context, user int64) (Access, error) {
	a := Access{TrafficGB: s.trafficBytes >> 30}
	all, ok := s.servers.(allServersRepository)
	if !ok || s.nodes == nil {
		return a, errors.New("access repository unavailable")
	}
	servers, err := all.GetAll(ctx)
	if err != nil {
		return a, err
	}
	sub, err := s.subs.GetLatestByUserID(ctx, user)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return a, err
	}
	ready := map[int]bool{}
	retry := map[int]bool{}
	if sub != nil {
		a.Until = sub.ExpiresAt
		a.Expired = !a.Until.After(s.now())
		a.Active = !a.Expired && sub.IsActive && sub.Status == "active"
		if a.Active {
			nodes, err := s.nodes.GetBySubscription(ctx, sub.ID)
			if err != nil {
				return Access{}, err
			}
			for _, n := range nodes {
				ready[n.ServerID] = usable(n)
				retry[n.ServerID] = n.Status == "retry"
			}
		}
	}
	for _, srv := range servers {
		if !srv.IsActive {
			continue
		}
		a.Locations = append(a.Locations, Location{srv.Name, ready[srv.ID]})
		a.Retry = a.Retry || retry[srv.ID]
		if ready[srv.ID] {
			a.Ready++
		}
	}
	if a.Ready > 0 && sub.SubscriptionToken != "" {
		a.URL = s.publicURL + "/subscription/" + sub.SubscriptionToken
	}
	if a.Active && len(a.Locations) == 0 {
		a.Retry = true
	}
	return a, nil
}
