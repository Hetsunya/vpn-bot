//go:build integration

package service

import (
	"context"
	"os"
	"strings"
	"sync"

	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"vpn-bot/internal/migrate"
	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
)

func sandbox(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	root, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(root.Close)
	schema := "checkout_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = root.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = root.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })
	cfg := root.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err = migrate.Apply(ctx, db, migrate.FindDir()); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, "INSERT INTO users(tg_id) VALUES(42)"); err != nil {
		t.Fatal(err)
	}

	servers := repository.NewServerRepo(db, make([]byte, 32))
	if err := servers.Create(ctx, &model.Server{Name: "master", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	return db
}
func TestCheckoutToUnifiedAccess(t *testing.T) {
	db := sandbox(t)
	ctx := t.Context()
	repo := repository.NewPaymentRepo(db)
	subs := NewSubscriptionService(repository.NewSubRepo(db), &repository.DeliveryStore{DB: db}, "https://example.org")
	one := &mockProvider{method: payment.Method{ID: "first", Name: "First", Currency: "EUR"}}
	two := &mockProvider{method: payment.Method{ID: "second", Name: "Second", Currency: "EUR"}}
	reg, err := payment.NewRegistry(one, two)
	if err != nil {
		t.Fatal(err)
	}
	pay := NewPaymentService(repo, subs, reg)
	var wg sync.WaitGroup
	ids := make(chan string, 8)
	for range cap(ids) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := pay.CreateInvoice(ctx, 42, "first", decimal.NewFromInt(1), 30, nil)
			if err != nil {
				t.Error(err)
				return
			}
			ids <- p.ID
		}()
	}
	wg.Wait()
	close(ids)
	var ref string
	for id := range ids {
		if ref != "" && ref != id {
			t.Fatal("duplicate invoice")
		}
		ref = id
	}
	if ref == "" {
		t.Fatal("no invoice")
	}
	if id, err := pay.RecentReference(ctx, 42); err != nil || id != ref {
		t.Fatal("missing invoice shortcut", err)
	}
	if id, err := pay.RecentReference(ctx, 43); err != nil || id != "" {
		t.Fatal("invoice shortcut leaked", err)
	}
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if i%2 == 0 {
				err = pay.ProcessWebhook(ctx, "first", "inv-alpha")
			} else {
				_, err = pay.CheckPayment(ctx, 42, ref)
			}
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	a, err := subs.Access(ctx, 42)
	if id, err := pay.RecentReference(ctx, 42); err != nil || id != "" {
		t.Fatal("applied invoice still open", err)
	}
	if err != nil || !a.Active || !a.Retry || a.URL != "" {
		t.Fatalf("expected one receipt and pending access: %v", err)
	}
	var count int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM payment_receipts").Scan(&count); err != nil || count != 1 {
		t.Fatal("missing receipt", err)
	}
}
