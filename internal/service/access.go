package service

import (
	"context"
	"errors"
	"time"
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

// Access reads the same persisted provisioning state as the subscription endpoint.
// It never requires the panel to be online and exposes only public node names.
func (s *SubscriptionService) Access(ctx context.Context, user int64) (Access, error) {
	a := Access{TrafficGB: s.trafficBytes >> 30}
	servers, err := s.servers.Locations(ctx)
	if err != nil {
		return a, err
	}
	sub, err := s.subs.GetLatestByUserID(ctx, user)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return a, err
	}
	var links []string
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
				if s.master != nil && n.ServerID == s.master.id {
					links = s.links(n)
				} else {
					ready[n.ServerID] = len(s.links(n)) > 0
				}
				retry[n.ServerID] = n.Status == "retry"
			}
		}
	}
	for _, srv := range servers {
		if !srv.IsActive {
			continue
		}
		a.Retry = a.Retry || retry[srv.ID]
		if s.master != nil {
			if srv.ID == s.master.id {
				a.Locations = s.master.locations(links)
				for _, loc := range a.Locations {
					if loc.Ready {
						a.Ready++
					}
				}
			}
			continue
		}
		a.Locations = append(a.Locations, Location{srv.Name, ready[srv.ID]})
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
