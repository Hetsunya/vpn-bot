//go:build integration

package service

import (
	"context"
	"os"
	"strings"
	"sync"
	"sync/atomic"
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

func TestCheckoutToUnifiedAccess(t *testing.T) {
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
	defer root.Close()
	schema := "checkout_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = root.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer root.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	cfg := root.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = migrate.Apply(ctx, db, migrate.FindDir()); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, "INSERT INTO users(tg_id) VALUES(42)"); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewPaymentRepo(db)
	servers := repository.NewServerRepo(db)
	subs := NewSubscriptionService(repository.NewSubRepo(db), servers, nil, 2096, 0, repository.NewNodeClientRepo(db))
	subs.SetPublicURL("https://example.org")
	subs.SetPanelFactory(func(s model.Server) PanelClient { return provisionPanel{fail: s.ID == 2} })
	one := &mockProvider{method: payment.Method{ID: "first", Name: "First", Currency: "EUR"}}
	two := &mockProvider{method: payment.Method{ID: "second", Name: "Second", Currency: "EUR"}}
	reg, err := payment.NewRegistry(one, two)
	if err != nil {
		t.Fatal(err)
	}
	pay := NewPaymentService(repo, subs, reg)
	var sent atomic.Int32
	pay.SetPaymentSuccessHandler(func(context.Context, model.Payment) func() { sent.Add(1); return func() {} })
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
	if err != nil || !a.Active || !a.Retry || a.URL != "" || sent.Load() != 1 {
		t.Fatalf("expected one receipt and pending access: %v", err)
	}
	for _, name := range []string{"One", "Two"} {
		if err := servers.Create(ctx, &model.Server{Name: name, IsActive: true, InboundIDs: []int{1}, PanelURL: "https://node.example"}); err != nil {
			t.Fatal(err)
		}
	}
	p, err := pay.CreateInvoice(ctx, 42, "second", decimal.NewFromInt(1), 30, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pay.CheckPayment(ctx, 42, p.ID); err != nil {
		t.Fatal(err)
	}
	renewed, err := subs.Access(ctx, 42)
	if err != nil || renewed.Ready != 1 || !renewed.Retry || len(renewed.Locations) != 2 || sent.Load() != 2 || !renewed.Until.Equal(a.Until.AddDate(0, 0, 30)) {
		t.Fatalf("renewal and partial provisioning: %v, ready=%d", err, renewed.Ready)
	}
	token := strings.TrimPrefix(renewed.URL, "https://example.org/subscription/")
	items, err := subs.UnifiedConfigurations(ctx, token)
	if err != nil || len(items) != 1 {
		t.Fatalf("unified link: %v, configs=%d", err, len(items))
	}
	subs.SetPanelFactory(func(model.Server) PanelClient { return provisionPanel{} })
	if _, err := subs.ReconcilePending(ctx, 100); err != nil {
		t.Fatal(err)
	}
	recovered, err := subs.Access(ctx, 42)
	if err != nil || recovered.URL != renewed.URL || recovered.Retry || recovered.Ready != 2 || sent.Load() != 2 || !recovered.Until.Equal(renewed.Until) {
		t.Fatalf("unexpected access after retry: %v", err)
	}
	if _, err := db.Exec(ctx, "UPDATE servers SET is_active=false WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if items, err := subs.UnifiedConfigurations(ctx, token); err != nil || len(items) != 1 || strings.Contains(items[0], "#One") {
		t.Fatal("disabled node visible")
	}
}
