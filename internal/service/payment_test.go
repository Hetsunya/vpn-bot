package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"vpn-bot/internal/model"
	"vpn-bot/internal/repository"
)

type memoryPayments struct {
	mu                               sync.Mutex
	p                                *model.Payment
	subscriptionErr                  error
	markErr                          error
	creates, claims, releases, marks int
}

func (m *memoryPayments) Create(_ context.Context, p *model.Payment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.creates++
	m.p = p
	return nil
}
func (m *memoryPayments) GetByInvoiceID(_ context.Context, id int64) (*model.Payment, error) {
	return m.GetByProviderInvoiceID(context.Background(), "cryptobot", id)
}
func (m *memoryPayments) GetByProviderInvoiceID(_ context.Context, provider string, id int64) (*model.Payment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.p == nil || m.p.Provider != provider || m.p.InvoiceID != id {
		return nil, repository.ErrNotFound
	}
	q := *m.p
	return &q, nil
}
func (m *memoryPayments) ClaimProcessing(_ context.Context, provider string, id int64) (*model.Payment, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.claims++
	if m.p == nil || m.p.Provider != provider || m.p.InvoiceID != id || m.p.Status != "active" {
		return nil, false, nil
	}
	m.p.Status = "processing"
	q := *m.p
	return &q, true, nil
}
func (m *memoryPayments) MarkPaid(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.marks++
	if m.markErr != nil {
		return m.markErr
	}
	if m.p.ID != id || m.p.Status != "processing" {
		return repository.ErrNotFound
	}
	m.p.Status = "paid"
	n := time.Now()
	m.p.PaidAt = &n
	return nil
}
func (m *memoryPayments) ReleaseProcessing(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.releases++
	if m.p.ID != id {
		return repository.ErrNotFound
	}
	m.p.Status = "active"
	return nil
}
func (m *memoryPayments) Update(_ context.Context, p *model.Payment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.p = p
	return nil
}

type fakeCrypto struct {
	confirmation *model.PaymentConfirmation
	err          error
}

func (f fakeCrypto) CreateInvoiceContext(context.Context, string, string, string, string) (int64, string, error) {
	return 7, "url", nil
}
func (f fakeCrypto) GetPaymentConfirmationContext(context.Context, int64) (*model.PaymentConfirmation, error) {
	return f.confirmation, f.err
}

type fakeSubscriptions struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (f *fakeSubscriptions) CreateSubscription(_ context.Context, user int64, days int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if user != 42 || days != 30 {
		return "", fmt.Errorf("unexpected subscription %d/%d", user, days)
	}
	return "url", f.err
}

func newPaymentTestService(repo *memoryPayments, sub *fakeSubscriptions, confirmation *model.PaymentConfirmation) *PaymentService {
	return NewPaymentService(repo, sub, fakeCrypto{confirmation: confirmation})
}
func testPayment() *model.Payment {
	return &model.Payment{ID: "p1", Provider: "cryptobot", UserTgID: 42, InvoiceID: 7, Amount: decimal.RequireFromString("10.50"), Asset: "USDT", Status: "active"}
}
func testConfirmation() *model.PaymentConfirmation {
	return &model.PaymentConfirmation{ProviderPaymentID: 7, Status: "paid", Amount: decimal.RequireFromString("10.50"), Asset: "USDT", Payload: `{"tg_id":42,"duration_days":30}`}
}
func testWebhook() WebhookData {
	return WebhookData{InvoiceID: 7, Status: "paid", Payload: `{"tg_id":42,"duration_days":30}`}
}

func TestProcessWebhookValidationAndLifecycle(t *testing.T) {
	cases := []struct {
		name      string
		mutate    func(*model.Payment, *model.PaymentConfirmation, *WebhookData)
		wantErr   bool
		wantCalls int
	}{
		{"initial activation", func(*model.Payment, *model.PaymentConfirmation, *WebhookData) {}, false, 1},
		{"unconfirmed", func(_ *model.Payment, c *model.PaymentConfirmation, _ *WebhookData) { c.Status = "active" }, true, 0},
		{"wrong amount", func(_ *model.Payment, c *model.PaymentConfirmation, _ *WebhookData) { c.Amount = decimal.NewFromInt(1) }, true, 0},
		{"wrong asset", func(_ *model.Payment, c *model.PaymentConfirmation, _ *WebhookData) { c.Asset = "TON" }, true, 0},
		{"wrong user", func(p *model.Payment, _ *model.PaymentConfirmation, _ *WebhookData) { p.UserTgID = 99 }, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, c, w := testPayment(), testConfirmation(), testWebhook()
			tc.mutate(p, c, &w)
			repo := &memoryPayments{p: p}
			sub := &fakeSubscriptions{}
			err := newPaymentTestService(repo, sub, c).ProcessWebhook(context.Background(), w)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v", err)
			}
			if sub.calls != tc.wantCalls {
				t.Fatalf("subscription calls=%d want %d", sub.calls, tc.wantCalls)
			}
			if !tc.wantErr && repo.p.Status != "paid" {
				t.Fatalf("status=%s", repo.p.Status)
			}
		})
	}
}

func TestProcessWebhookIsIdempotentAndConcurrent(t *testing.T) {
	repo := &memoryPayments{p: testPayment()}
	sub := &fakeSubscriptions{}
	service := newPaymentTestService(repo, sub, testConfirmation())
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- service.ProcessWebhook(context.Background(), testWebhook()) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if sub.calls != 1 || repo.marks != 1 || repo.p.Status != "paid" {
		t.Fatalf("calls=%d marks=%d status=%s", sub.calls, repo.marks, repo.p.Status)
	}
	if err := service.ProcessWebhook(context.Background(), testWebhook()); err != nil {
		t.Fatal(err)
	}
	if sub.calls != 1 {
		t.Fatal("duplicate payment extended subscription")
	}
}

func TestProcessWebhookReleasesClaimWhenSubscriptionFails(t *testing.T) {
	repo := &memoryPayments{p: testPayment()}
	sub := &fakeSubscriptions{err: errors.New("panel down")}
	err := newPaymentTestService(repo, sub, testConfirmation()).ProcessWebhook(context.Background(), testWebhook())
	if err == nil || repo.p.Status != "active" || repo.releases != 1 {
		t.Fatalf("err=%v status=%s releases=%d", err, repo.p.Status, repo.releases)
	}
}

func TestProcessWebhookKeepsProcessingStateWhenMarkPaidFails(t *testing.T) {
	repo := &memoryPayments{p: testPayment(), markErr: errors.New("database unavailable")}
	sub := &fakeSubscriptions{}
	err := newPaymentTestService(repo, sub, testConfirmation()).ProcessWebhook(context.Background(), testWebhook())
	if err == nil || repo.p.Status != "processing" || sub.calls != 1 {
		t.Fatalf("err=%v status=%s calls=%d", err, repo.p.Status, sub.calls)
	}
}
