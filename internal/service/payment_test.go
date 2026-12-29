package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
)

type memoryPayments struct {
	mu                         sync.Mutex
	p                          *model.Payment
	applies                    int
	applyErr, markErr, syncErr error
}

func (m *memoryPayments) GetByID(_ context.Context, id string) (*model.Payment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.p == nil || m.p.ID != id {
		return nil, repository.ErrNotFound
	}
	copy := *m.p
	return &copy, nil
}
func (m *memoryPayments) RecentInvoice(ctx context.Context, _ int64) (*model.Payment, error) {
	return m.GetByID(ctx, m.p.ID)
}
func (m *memoryPayments) GetByProviderInvoiceID(ctx context.Context, provider, id string) (*model.Payment, error) {
	p, err := m.GetByID(ctx, m.p.ID)
	if err != nil || p.Provider != provider || p.InvoiceID != id {
		return nil, repository.ErrNotFound
	}
	return p, nil
}
func (m *memoryPayments) Checkout(_ context.Context, p *model.Payment, fn func() error) (*model.Payment, error) {
	if err := fn(); err != nil {
		return nil, err
	}
	m.p = p
	return p, nil
}
func (m *memoryPayments) Expire(context.Context, string) error                        { m.p.Status = "expired"; return nil }
func (m *memoryPayments) LeaveInvoice(context.Context, int64, int) error              { return nil }
func (m *memoryPayments) SetInvoiceMessage(context.Context, string, int64, int) error { return nil }
func (m *memoryPayments) ApplyConfirmedPayment(_ context.Context, provider, id string, days int, _ time.Time, draft *model.Subscription) (*model.PaymentApplication, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.applyErr != nil {
		return nil, false, m.applyErr
	}
	if m.p.Provider != provider || m.p.InvoiceID != id || draft.UserTgID != m.p.UserTgID || days != 30 {
		return nil, false, errors.New("bad application")
	}
	if m.p.Status != "active" {
		return nil, false, nil
	}
	m.applies++
	m.p.Status = "applied"
	return &model.PaymentApplication{PaymentID: m.p.ID, Subscription: *draft, CreateClient: true}, true, nil
}
func (m *memoryPayments) MarkAccessSync(_ context.Context, _ string, err error) error {
	m.syncErr = err
	return m.markErr
}

type mockProvider struct {
	method       payment.Method
	confirmation model.PaymentConfirmation
	err          error
	requests     atomic.Int32
}

func (f *mockProvider) Method() payment.Method { return f.method }
func (f *mockProvider) Create(_ context.Context, r payment.Request) (payment.Invoice, error) {
	if (r.ReturnURL != "") != f.method.ReturnButton {
		return payment.Invoice{}, errors.New("wrong return capability")
	}
	f.confirmation = model.PaymentConfirmation{Reference: r.Reference, Status: model.Confirmed, Asset: r.Currency, Amount: r.Amount, ProviderPaymentID: "inv-alpha"}
	return payment.Invoice{ID: "inv-alpha", URL: "https://invoice.example/pay"}, nil
}
func (f *mockProvider) Lookup(context.Context, string) (*model.PaymentConfirmation, error) {
	f.requests.Add(1)
	return &f.confirmation, f.err
}

type fakeSubscriptions struct {
	calls atomic.Int32
	err   error
}

func (f *fakeSubscriptions) PrepareSubscription(_ context.Context, user int64, days int) (*model.Subscription, error) {
	return &model.Subscription{UserTgID: user, TariffDays: days}, nil
}
func (f *fakeSubscriptions) SyncPaymentSubscription(_ context.Context, _ *model.Subscription, _ bool) error {
	f.calls.Add(1)
	return f.err
}
func setupPayment(t *testing.T) (*PaymentService, *memoryPayments, *fakeSubscriptions, *mockProvider) {
	t.Helper()
	provider := &mockProvider{method: payment.Method{ID: "mock", Name: "Test", Currency: "EUR"}}
	other := &mockProvider{method: payment.Method{ID: "other", Name: "Test 2", Currency: "USD", ReturnButton: true}}
	reg, err := payment.NewRegistry(provider, other)
	if err != nil {
		t.Fatal(err)
	}
	repo := &memoryPayments{}
	subs := &fakeSubscriptions{}
	s := NewPaymentService(repo, subs, reg)
	p, err := s.CreateInvoice(context.Background(), 42, "mock", decimal.RequireFromString("10.50"), 30, func(string) string { t.Fatal("unexpected return link"); return "" })
	if err != nil || p.Asset != "EUR" || p.InvoiceID != "inv-alpha" {
		t.Fatalf("create: %v", err)
	}
	return s, repo, subs, provider
}
func TestProcessWebhookValidationAndLifecycle(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*model.PaymentConfirmation)
		valid  bool
	}{
		{"initial activation", func(*model.PaymentConfirmation) {}, true},
		{"unconfirmed", func(c *model.PaymentConfirmation) { c.Status = model.Awaiting }, false},
		{"wrong amount", func(c *model.PaymentConfirmation) { c.Amount = decimal.NewFromInt(1) }, false},
		{"wrong asset", func(c *model.PaymentConfirmation) { c.Asset = "USD" }, false},
		{"wrong reference", func(c *model.PaymentConfirmation) { c.Reference = uuid.NewString() }, false},
		{"wrong invoice", func(c *model.PaymentConfirmation) { c.ProviderPaymentID = "other" }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, repo, sub, provider := setupPayment(t)
			test.change(&provider.confirmation)
			err := s.ProcessWebhook(context.Background(), "mock", "inv-alpha")
			if (err == nil) != test.valid || (sub.calls.Load() == 1) != test.valid || (repo.p.Status == "applied") != test.valid {
				t.Fatalf("bad verification: %v", err)
			}
		})
	}
}
func TestManualOwnershipAndStates(t *testing.T) {
	s, repo, _, provider := setupPayment(t)
	ctx := context.Background()
	if _, err := s.CheckPayment(ctx, 99, repo.p.ID); !errors.Is(err, repository.ErrNotFound) || provider.requests.Load() != 0 {
		t.Fatal("owner check must precede lookup")
	}
	provider.err = errors.New("offline")
	if _, err := s.CheckPayment(ctx, 42, repo.p.ID); err == nil {
		t.Fatal("provider failure ignored")
	}
	provider.err = nil
	for _, state := range []model.InvoiceStatus{model.Awaiting, model.Expired} {
		provider.confirmation.Status = state
		got, err := s.CheckPayment(ctx, 42, repo.p.ID)
		if err != nil || got.Status != state || repo.applies != 0 {
			t.Fatal("wrong unpaid state")
		}
	}
	if repo.p.Status != "expired" {
		t.Fatal("expiry not persisted")
	}
}
func TestProcessWebhookIsIdempotentAndConcurrent(t *testing.T) {
	s, repo, sub, _ := setupPayment(t)
	var sent, edits atomic.Int32
	s.SetPaymentSuccessHandler(func(context.Context, model.Payment) func() { sent.Add(1); return func() { edits.Add(1) } })
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if i%2 == 0 {
				err = s.ProcessWebhook(ctx, "mock", "inv-alpha")
			} else {
				_, err = s.CheckPayment(ctx, 42, repo.p.ID)
			}
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if err := s.ProcessWebhook(ctx, "mock", "inv-alpha"); err != nil {
		t.Fatal(err)
	}
	if repo.applies != 1 || sub.calls.Load() != 1 || sent.Load() != 1 || edits.Load() != 1 {
		t.Fatal("duplicate payment, provisioning or notification")
	}
}
func TestFailedApplicationCanRetry(t *testing.T) {
	s, repo, sub, _ := setupPayment(t)
	repo.applyErr = errors.New("rollback")
	if err := s.ProcessWebhook(context.Background(), "mock", "inv-alpha"); err == nil || repo.p.Status != "active" || sub.calls.Load() != 0 {
		t.Fatal("rollback lost")
	}
	repo.applyErr = nil
	if err := s.ProcessWebhook(context.Background(), "mock", "inv-alpha"); err != nil || repo.applies != 1 {
		t.Fatal("retry failed")
	}
}
func TestDelayedProvisioningRetainsPayment(t *testing.T) {
	s, repo, sub, _ := setupPayment(t)
	sub.err = errors.New("offline")
	repo.markErr = errors.New("database unavailable")
	sent := false
	s.SetPaymentSuccessHandler(func(context.Context, model.Payment) func() {
		if sub.calls.Load() != 0 {
			t.Fatal("receipt delayed until panel response")
		}
		sent = true
		return func() {}
	})
	for range 2 {
		if _, err := s.CheckPayment(context.Background(), 42, repo.p.ID); err != nil {
			t.Fatal(err)
		}
	}
	if !sent || repo.p.Status != "applied" || repo.syncErr == nil || sub.calls.Load() != 1 {
		t.Fatal("lost applied payment")
	}
}
func TestMultipleMethodsAndLegacyOwner(t *testing.T) {
	s, repo, _, provider := setupPayment(t)
	ctx := context.Background()
	if len(s.Methods()) != 2 {
		t.Fatal("missing methods")
	}
	repo.p.DurationDays = 0
	provider.confirmation.LegacyUser = 99
	provider.confirmation.LegacyDays = 30
	if err := s.ProcessWebhook(ctx, "mock", "inv-alpha"); err == nil {
		t.Fatal("legacy wrong user accepted")
	}
	provider.confirmation.LegacyUser = 42
	if err := s.ProcessWebhook(ctx, "mock", "inv-alpha"); err != nil {
		t.Fatal(err)
	}
	p, err := s.CreateInvoice(ctx, 42, "other", decimal.NewFromInt(3), 30, func(string) string { return "https://example.org" })
	if err != nil || p.Asset != "USD" {
		t.Fatal(err)
	}
	if _, err = s.CheckPayment(ctx, 42, p.ID); err != nil || repo.applies != 2 {
		t.Fatal("second method failed")
	}
}

func TestPlanCheckoutUsesSelectedMethod(t *testing.T) {
	s, repo, _, _ := setupPayment(t)
	plan := payment.Plans(30, decimal.NewFromInt(10))[1]
	if _, err := s.CheckoutPlan(context.Background(), 42, "disabled", plan, nil); err == nil {
		t.Fatal("disabled provider accepted")
	}
	p, err := s.CheckoutPlan(context.Background(), 42, "other", plan, func(ref string) string { return "https://t.me/ExampleBot?start=pay_" + ref })
	if err != nil || p.ID != repo.p.ID || !p.Amount.Equal(decimal.NewFromInt(27)) || p.DurationDays != 90 || p.Asset != "USD" {
		t.Fatal("wrong checkout quote", err)
	}
}
