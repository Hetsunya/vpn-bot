package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"strings"
	"sync/atomic"
	"time"
	"vpn-bot/internal/model"
	"vpn-bot/internal/repository"
)

type SubscriptionService struct {
	turn      atomic.Uint64
	subs      repository.SubRepo
	jobs      *repository.DeliveryStore
	master    *masterPanel
	publicURL string
}

func NewSubscriptionService(subs repository.SubRepo, jobs *repository.DeliveryStore, base string) *SubscriptionService {
	return &SubscriptionService{subs: subs, jobs: jobs, publicURL: strings.TrimRight(base, "/")}
}
func (s *SubscriptionService) PublicSubscriptionURL(token string) string {
	return s.publicURL + "/subscription/" + token
}

func (s *SubscriptionService) PrepareSubscription(_ context.Context, user int64, days int) (*model.Subscription, error) {
	if days <= 0 || s.publicURL == "" {
		return nil, errors.New("invalid subscription term or origin")
	}
	id, token := uuid.NewString(), uuid.NewString()
	return &model.Subscription{ID: id, UserTgID: user, ClientEmail: "sub_" + id, PanelClientID: uuid.NewString(), SubscriptionToken: token, SubscriptionURL: s.PublicSubscriptionURL(token), ExpiresAt: time.Now().UTC().AddDate(0, 0, days), IsActive: true, Status: "active", TariffDays: days}, nil
}
func (s *SubscriptionService) DisableExpiredSubscriptions(ctx context.Context) (int, error) {
	return s.subs.ExpireDue(ctx, time.Now().UTC(), 500)
}
func (s *SubscriptionService) GetActiveCount(ctx context.Context) (int64, error) {
	return s.subs.GetActiveCount(ctx, time.Now().UTC())
}
