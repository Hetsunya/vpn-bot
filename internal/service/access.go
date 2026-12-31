package service

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"vpn-bot/internal/repository"
)

type Location struct {
	Name  string
	Ready bool
}
type Access struct {
	Active, Expired, Retry, Suspended bool
	Until                             time.Time
	PeriodStart                       *time.Time
	TariffDays                        int
	URL                               string
	Ready                             int
	Locations                         []Location
}

var ErrUnavailable = errors.New("safe subscription not available yet")

func (s *SubscriptionService) links(a *repository.AccessRow) ([]string, error) {
	if !a.Active || a.Suspended {
		return nil, repository.ErrNotFound
	}
	if !a.Safe || s.master == nil || a.Policy != s.master.fingerprint || a.Snapshot == "" {
		return nil, ErrUnavailable
	}
	links := strings.Split(a.Snapshot, "\n")
	if len(links) != len(s.master.policy) {
		return nil, ErrUnavailable
	}
	seen := map[string]bool{}
	for _, line := range links {
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "vless" || u.User == nil || u.User.String() != a.UUID || u.Host == "" || seen[u.Host] || u.Query().Get("security") != "reality" {
			return nil, ErrUnavailable
		}
		approved := false
		for _, target := range s.master.policy {
			if u.Host == net.JoinHostPort(target.Host, strconv.Itoa(target.Port)) {
				approved = true
				break
			}
		}
		if !approved {
			return nil, ErrUnavailable
		}
		seen[u.Host] = true
	}
	return links, nil
}
func (s *SubscriptionService) UnifiedConfigurations(ctx context.Context, token string) ([]string, error) {
	row, err := s.subs.ReadAccess(ctx, 0, token)
	if err != nil {
		return nil, err
	}
	return s.links(row)
}
func (s *SubscriptionService) Access(ctx context.Context, user int64) (Access, error) {
	row, err := s.subs.ReadAccess(ctx, user, "")
	if errors.Is(err, repository.ErrNotFound) {
		return Access{}, nil
	}
	if err != nil {
		return Access{}, err
	}
	a := Access{Active: row.Active, Expired: !row.Until.After(time.Now()), Until: row.Until, Suspended: row.Suspended, TariffDays: row.Days, PeriodStart: row.Start}
	links, e := s.links(row)
	a.Retry = a.Active && (e != nil || row.Pending)
	if e == nil {
		for _, l := range links {
			u, _ := url.Parse(l)
			a.Locations = append(a.Locations, Location{u.Fragment, true})
		}
		a.Ready = len(links)
		a.URL = s.publicURL + "/subscription/" + row.Token
		if strings.HasSuffix(row.URL, "/subscription/"+row.Token) && strings.HasPrefix(row.URL, "https://") {
			a.URL = row.URL
		}
	}
	return a, nil
}
