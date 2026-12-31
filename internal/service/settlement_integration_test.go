//go:build integration

package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"testing"
	"time"
	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
)

type historyFixture struct {
	mockProvider
	offsets  []int
	creates  int
	lost     bool
	before   func()
	invoices map[string]*model.PaymentConfirmation
}

func (f *historyFixture) Create(_ context.Context, r payment.Request) (payment.Invoice, error) {
	f.before()
	f.creates++
	id := fmt.Sprint(f.creates)
	f.invoices[id] = &model.PaymentConfirmation{Reference: r.Reference, Status: model.Confirmed, Asset: r.Currency, Amount: r.Amount, ProviderPaymentID: id}
	if f.lost {
		return payment.Invoice{}, context.DeadlineExceeded
	}
	return payment.Invoice{ID: id, URL: "https://invoice.example/" + id}, nil
}
func (f *historyFixture) Lookup(_ context.Context, id string) (*model.PaymentConfirmation, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.invoices[id], nil
}
func (f *historyFixture) PaidPage(_ context.Context, offset, count int) ([]string, error) {
	f.offsets = append(f.offsets, offset)
	if offset == 0 {
		page := make([]string, count)
		for i := range page {
			page[i] = "1"
		}
		return page, nil
	}
	return []string{"1", "2", "3", "orphan", "old"}, nil
}
func TestSettlementRecovery(t *testing.T) {
	db := sandbox(t)
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	count := func(sql string, want int) {
		t.Helper()
		var n int
		check(db.QueryRow(ctx, sql).Scan(&n))
		if n != want {
			t.Fatalf("%s got %d want %d", sql, n, want)
		}
	}
	f := &historyFixture{invoices: map[string]*model.PaymentConfirmation{}, before: func() { count("SELECT count(*) FROM payments WHERE status='creating'", 1) }}
	f.method = payment.Method{ID: "first", Name: "First", Currency: "EUR", Account: "test:11"}
	reg, err := payment.NewRegistry(f)
	check(err)
	repo := repository.NewPaymentRepo(db)
	newService := func() *PaymentService {
		return NewPaymentService(repo, NewSubscriptionService(repository.NewSubRepo(db), &repository.DeliveryStore{DB: db}, "https://example.org"), reg)
	}
	store := repository.Settlements{DB: db}
	run := func() { check(newService().Recover(ctx, store, f.method)) }
	create := func(days int) error {
		_, err := newService().CreateInvoice(ctx, 42, "first", decimal.NewFromInt(1), days, nil)
		return err
	}
	check(create(30))
	check(create(60))
	_, err = db.Exec(ctx, "UPDATE payments SET status='expired' WHERE invoice_id='2'")
	check(err)
	f.lost = true
	first := create(90)
	if first == nil || create(90) == nil || f.creates != 3 {
		t.Fatal("unobserved creation retried")
	}
	old := &model.Payment{ID: uuid.NewString(), UserTgID: 42, Account: f.method.Account, InvoiceID: "old", Provider: "first", DurationDays: 30, Amount: decimal.NewFromInt(2), Asset: "EUR", CreatedAt: time.Now().AddDate(0, 0, -12), Status: "expired"}
	check(repo.Create(ctx, old))
	f.invoices["old"] = &model.PaymentConfirmation{ProviderPaymentID: "old", Reference: old.ID, Status: model.Confirmed, Amount: old.Amount, Asset: old.Asset}
	run()
	count("SELECT count(*) FROM payment_applications", 2)
	run()
	run()
	if fmt.Sprint(f.offsets) != "[0 45 0]" {
		t.Fatal(f.offsets)
	}
	count("SELECT count(*) FROM settlement_evidence", 3)
	count("SELECT count(*) FROM payment_receipts", 3)
	count("SELECT count(*) FROM settlement_review", 3)
	count("SELECT count(*) FROM settlement_evidence WHERE term_days=60", 1)
	count("SELECT count(*) FROM subscriptions WHERE expires_at>now()+interval '119 days' AND expires_at<now()+interval '121 days'", 1)
	if _, err = db.Exec(ctx, "UPDATE settlement_evidence SET term_days=1"); err == nil {
		t.Fatal("evidence mutable")
	}
	if _, err = db.Exec(ctx, "UPDATE payments SET duration_days=1"); err == nil {
		t.Fatal("term mutable")
	}
	f.lost = false
	check(create(120))
	f.err = errors.New("temporary")
	run()
	count("SELECT count(*) FROM payments WHERE lookup_failures=1 AND check_after>now()", 1)
	f.err = nil
	f.invoices["4"].Reference = f.invoices["1"].Reference
	_, err = db.Exec(ctx, "UPDATE payments SET check_after=now() WHERE invoice_id='4'")
	check(err)
	run()
	count("SELECT count(*) FROM settlement_review WHERE reason='invoice or terms mismatch'", 1)
	count("SELECT count(*) FROM settlement_evidence", 3)
	if _, _, err := repo.ApplyConfirmedPayment(ctx, "first", "4", 120, time.Now(), nil); err == nil {
		t.Fatal("unreviewed grant")
	}
	f.method.Account = "another"
	if err := newService().ProcessWebhook(ctx, "first", "1"); err == nil {
		t.Fatal("second account replay")
	}
}
