package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
)

type PaymentRepository interface {
	AtomicPaymentRepository
	GetByID(context.Context, string) (*model.Payment, error)
	RecentInvoice(context.Context, int64) (*model.Payment, error)
	GetByProviderInvoiceID(context.Context, string, string) (*model.Payment, error)
	Checkout(context.Context, *model.Payment, func() error) (*model.Payment, error)
	LeaveInvoice(context.Context, int64, int) error
	SetInvoiceMessage(context.Context, string, int64, int) error
	Expire(context.Context, string) error
}
type AtomicPaymentRepository interface {
	ApplyConfirmedPayment(context.Context, string, string, int, time.Time, *model.Subscription) (*model.PaymentApplication, bool, error)
}
type PaymentSubscriptionSyncer interface {
	PrepareSubscription(context.Context, int64, int) (*model.Subscription, error)
}
type PaymentService struct {
	payments      PaymentRepository
	subscriptions PaymentSubscriptionSyncer
	providers     *payment.Registry
	Wake          chan struct{}
	Reviews       *repository.Settlements
}

func NewPaymentService(repo PaymentRepository, subs PaymentSubscriptionSyncer, providers *payment.Registry) *PaymentService {
	return &PaymentService{payments: repo, subscriptions: subs, providers: providers}
}

func (s *PaymentService) Methods() []payment.Method { return s.providers.Methods() }

func (s *PaymentService) RecentReference(ctx context.Context, user int64) (string, error) {
	p, err := s.payments.RecentInvoice(ctx, user)
	if errors.Is(err, repository.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if p.UserTgID != user || s.providers.Get(p.Provider) == nil {
		return "", nil
	}
	return p.ID, nil
}

func (s *PaymentService) CheckoutPlan(ctx context.Context, user int64, provider string, plan payment.Plan, returnLink func(string) string) (*model.Payment, error) {
	adapter := s.providers.Get(provider)
	if adapter == nil {
		return nil, errors.New("payment method unavailable")
	}
	return s.CreateInvoice(ctx, user, provider, plan.Price(adapter.Method()), plan.Days, returnLink)
}

func (s *PaymentService) CreateInvoice(ctx context.Context, user int64, provider string, amount decimal.Decimal, days int, returnLink func(string) string) (*model.Payment, error) {
	adapter := s.providers.Get(provider)
	if adapter == nil || user <= 0 || days <= 0 || !amount.IsPositive() || !amount.Equal(amount.Round(2)) {
		return nil, errors.New("invalid invoice request")
	}
	method := adapter.Method()
	if verifier, ok := adapter.(interface{ CheckAccount(context.Context) error }); ok {
		if err := verifier.CheckAccount(ctx); err != nil {
			return nil, err
		}
	}
	p := &model.Payment{ID: uuid.NewString(), Account: method.Account, OrderVersion: 1, Provider: method.ID, UserTgID: user, Amount: amount, Asset: method.Currency, DurationDays: days, Status: "active", CreatedAt: time.Now().UTC()}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return s.payments.Checkout(ctx, p, func() error {
		req := payment.Request{Reference: orderReference(p), Amount: amount, Currency: p.Asset}
		if method.ReturnButton && returnLink != nil {
			req.ReturnURL = returnLink(p.ID)
		}
		inv, err := adapter.Create(ctx, req)
		if err != nil {
			return err
		}
		link, err := url.Parse(inv.URL)
		if err != nil || link.Scheme != "https" || link.Hostname() == "" || link.User != nil || inv.ID == "" {
			return errors.New("invalid provider invoice")
		}
		p.InvoiceID, p.PayURL, p.ExpiresAt = inv.ID, inv.URL, inv.ExpiresAt
		return nil
	})
}

func (s *PaymentService) TrackInvoice(ctx context.Context, p *model.Payment, id int) error {
	return s.payments.SetInvoiceMessage(ctx, p.ID, p.UserTgID, id)
}

type PaymentResult struct {
	Payment *model.Payment
	Status  model.InvoiceStatus
}

func (s *PaymentService) CheckPayment(ctx context.Context, user int64, ref string) (PaymentResult, error) {
	p, err := s.payments.GetByID(ctx, ref)
	if err != nil {
		return PaymentResult{}, err
	}
	if p.UserTgID != user {
		return PaymentResult{}, repository.ErrNotFound
	}
	return s.verifyOrReview(ctx, p)
}

// Called only after the provider's HTTP adapter authenticates the webhook.
func (s *PaymentService) ProcessWebhook(ctx context.Context, provider, invoice string) error {
	p, err := s.payments.GetByProviderInvoiceID(ctx, provider, invoice)
	if errors.Is(err, repository.ErrNotFound) && s.Reviews != nil && s.providers.Get(provider) != nil {
		return s.Reviews.Review(ctx, s.providers.Get(provider).Method(), invoice, "unmatched settlement")
	}
	if err != nil {
		return err
	}
	result, err := s.verifyOrReview(ctx, p)
	if err == nil && result.Status != model.Confirmed {
		return errors.New("payment not confirmed")
	}
	return err
}

func (s *PaymentService) verifyOrReview(ctx context.Context, p *model.Payment) (PaymentResult, error) {
	result, err := s.verify(ctx, p)
	if errors.Is(err, errMismatch) && s.Reviews != nil {
		err = errors.Join(err, s.Reviews.Review(ctx, s.providers.Get(p.Provider).Method(), p.InvoiceID, "invoice or terms mismatch"))
	}
	return result, err
}

var errMismatch = errors.New("provider settlement requires review")

func orderReference(p *model.Payment) string {
	if p.OrderVersion == 0 {
		return p.ID
	}
	return fmt.Sprintf("v1:%s:%x", p.ID, sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d|%d|%s|%s", p.ID, p.Account, p.UserTgID, p.DurationDays, p.Amount.String(), p.Asset))))
}
func (s *PaymentService) verify(ctx context.Context, p *model.Payment) (PaymentResult, error) {
	result := PaymentResult{Payment: p}
	adapter := s.providers.Get(p.Provider)
	if adapter == nil {
		return result, errors.New("payment method unavailable")
	}
	if p.Account != adapter.Method().Account || p.OrderVersion < 0 || p.OrderVersion > 1 {
		return result, errMismatch
	}
	c, err := adapter.Lookup(ctx, p.InvoiceID)
	if err != nil {
		return result, err
	}
	if p.UserTgID <= 0 || c == nil || c.ProviderPaymentID != p.InvoiceID || !p.Amount.IsPositive() || !c.Amount.Equal(p.Amount) || c.Asset != p.Asset {
		return result, errMismatch
	}
	days := p.DurationDays
	if days == 0 && p.OrderVersion == 0 && c.LegacyUser == p.UserTgID && c.LegacyDays > 0 {
		days = c.LegacyDays
	} else if days <= 0 || c.Reference != orderReference(p) {
		return result, errMismatch
	}
	result.Status = c.Status
	switch c.Status {
	case model.Awaiting:
		return result, nil
	case model.Expired:
		return result, s.payments.Expire(ctx, p.ID)
	case model.Confirmed:
	default:
		return result, errors.New("unknown payment state")
	}
	if p.Status == "applied" {
		return result, nil
	}
	if p.Status != "active" && p.Status != "expired" {
		return result, errMismatch
	}
	repo := s.payments
	draft, err := s.subscriptions.PrepareSubscription(ctx, p.UserTgID, days)
	if err != nil {
		return result, err
	}
	_, won, err := repo.ApplyConfirmedPayment(ctx, p.Provider, p.InvoiceID, days, time.Now().UTC(), draft)
	if err != nil || !won {
		return result, err
	}

	// Both the receipt and delivery job are already durable.
	select {
	case s.Wake <- struct{}{}:
	default:
	}
	return result, nil
}
func (s *PaymentService) LeaveInvoice(ctx context.Context, user int64, message int) error {
	return s.payments.LeaveInvoice(ctx, user, message)
}
