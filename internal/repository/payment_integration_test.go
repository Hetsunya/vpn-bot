//go:build integration

package repository

import (
	"context"

	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"vpn-bot/internal/model"
)

func TestPaymentApplicationPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	t.Run("fresh schema applies every migration", func(t *testing.T) { _, cleanup := integrationPool(t, ctx, dsn, 9); cleanup() })
	t.Run("upgrade from migration 2", func(t *testing.T) { _, cleanup := integrationPool(t, ctx, dsn, 2); cleanup() })
	t.Run("application semantics", func(t *testing.T) {
		pool, cleanup := integrationPool(t, ctx, dsn, 9)
		defer cleanup()
		repo := NewPaymentRepo(pool)
		base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		sub := seedSubscription(t, ctx, pool, 1, base.Add(10*24*time.Hour))
		seedPayment(t, ctx, repo, "p1", 1, 101)
		app, applied, err := repo.ApplyConfirmedPayment(ctx, "cryptobot", "101", 30, base, nil)
		if err != nil || !applied {
			t.Fatalf("apply=%v applied=%v", err, applied)
		}
		if !app.Subscription.ExpiresAt.Equal(base.Add(40 * 24 * time.Hour)) {
			t.Fatalf("expiry=%s", app.Subscription.ExpiresAt)
		}
		again, applied, err := repo.ApplyConfirmedPayment(ctx, "cryptobot", "101", 30, base, nil)
		if err != nil || applied || again.Subscription.ID != sub.ID {
			t.Fatalf("repeat err=%v applied=%v", err, applied)
		}
		got := getSubscription(t, ctx, pool, sub.ID)
		if !got.ExpiresAt.Equal(base.Add(40 * 24 * time.Hour)) {
			t.Fatalf("double extension %s", got.ExpiresAt)
		}
	})
	t.Run("concurrent handlers apply once", func(t *testing.T) {
		pool, cleanup := integrationPool(t, ctx, dsn, 9)
		defer cleanup()
		repo := NewPaymentRepo(pool)
		base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		sub := seedSubscription(t, ctx, pool, 1, base)
		seedPayment(t, ctx, repo, "p1", 1, 101)
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _, err := repo.ApplyConfirmedPayment(context.Background(), "cryptobot", "101", 30, base, nil)
				errs <- err
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		if got := getSubscription(t, ctx, pool, sub.ID); !got.ExpiresAt.Equal(base.AddDate(0, 0, 30)) {
			t.Fatalf("expiry=%s", got.ExpiresAt)
		}
	})
	t.Run("different payments preserve remaining time", func(t *testing.T) {
		pool, cleanup := integrationPool(t, ctx, dsn, 9)
		defer cleanup()
		repo := NewPaymentRepo(pool)
		base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		sub := seedSubscription(t, ctx, pool, 1, base.Add(5*24*time.Hour))
		seedPayment(t, ctx, repo, "p1", 1, 101)
		seedPayment(t, ctx, repo, "p2", 1, 102)
		for _, invoice := range []int64{101, 102} {
			if _, _, err := repo.ApplyConfirmedPayment(ctx, "cryptobot", fmt.Sprint(invoice), 30, base, nil); err != nil {
				t.Fatal(err)
			}
		}
		if got := getSubscription(t, ctx, pool, sub.ID); !got.ExpiresAt.Equal(base.Add(65 * 24 * time.Hour)) {
			t.Fatalf("expiry=%s", got.ExpiresAt)
		}
	})
	t.Run("rollback and retryable sync", func(t *testing.T) {
		pool, cleanup := integrationPool(t, ctx, dsn, 9)
		defer cleanup()
		repo := NewPaymentRepo(pool)
		base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		seedUser(t, ctx, pool, 1)
		seedPayment(t, ctx, repo, "p1", 1, 101)
		bad := &model.Subscription{ID: uuid.NewString(), UserTgID: 99}
		if _, _, err := repo.ApplyConfirmedPayment(ctx, "cryptobot", "101", 30, base, bad); err == nil {
			t.Fatal("expected rollback")
		}
		var status string
		if err := pool.QueryRow(ctx, `SELECT status FROM payments WHERE provider='cryptobot' AND invoice_id='101'`).Scan(&status); err != nil || status != "active" {
			t.Fatalf("status=%s err=%v", status, err)
		}
		draft := newDraft(1, base, 30)
		draft.SubscriptionToken = uuid.NewString()
		if err := pool.QueryRow(ctx, `INSERT INTO servers(name,panel_url,api_secret) VALUES('test','https://node','x') RETURNING id`).Scan(&draft.ServerID); err != nil {
			t.Fatal(err)
		}
		app, applied, err := repo.ApplyConfirmedPayment(ctx, "cryptobot", "101", 30, base, draft)
		if err != nil || !applied {
			t.Fatalf("apply %v %v", err, applied)
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM node_clients WHERE subscription_id=$1", app.Subscription.ID).Scan(&count); err != nil || count != 1 {
			t.Fatal("missing durable grant job", err)
		}
	})
}

func integrationPool(t *testing.T, ctx context.Context, dsn string, through int) (*pgxpool.Pool, func()) {
	t.Helper()
	schema := "it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	root, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = root.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("../../migrations/*.up.sql")
	if err != nil || len(files) < through {
		t.Fatalf("missing migrations: %v", err)
	}
	for i, path := range files {
		if i >= through && through != 2 {
			break
		}
		sql, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("migration %s: %v", path, err)
		}
	}
	return pool, func() { pool.Close(); _, _ = root.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); root.Close() }
}
func seedUser(t *testing.T, ctx context.Context, p *pgxpool.Pool, id int64) {
	t.Helper()
	if _, err := p.Exec(ctx, `INSERT INTO users(tg_id,username) VALUES($1,'u')`, id); err != nil {
		t.Fatal(err)
	}
}
func seedSubscription(t *testing.T, ctx context.Context, p *pgxpool.Pool, user int64, expiry time.Time) *model.Subscription {
	t.Helper()
	seedUser(t, ctx, p, user)
	var server int
	if err := p.QueryRow(ctx, `INSERT INTO servers(name,panel_url,api_secret) VALUES('s','https://node','x') ON CONFLICT ((true)) DO UPDATE SET name='s' RETURNING id`).Scan(&server); err != nil {
		t.Fatal(err)
	}
	s := newDraft(user, expiry, 0)
	s.ServerID = server
	s.ExpiresAt = expiry
	if _, err := p.Exec(ctx, `INSERT INTO subscriptions(`+subscriptionColumns+`) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, s.ID, s.UserTgID, s.ServerID, s.ClientEmail, s.PanelClientID, s.SubID, s.SubscriptionURL, s.ExpiresAt, s.IsActive); err != nil {
		t.Fatal(err)
	}
	return s
}
func newDraft(user int64, expiry time.Time, _ int) *model.Subscription {
	return &model.Subscription{ID: uuid.NewString(), UserTgID: user, ServerID: 1, ClientEmail: "e" + uuid.NewString(), PanelClientID: uuid.NewString(), SubID: uuid.NewString(), SubscriptionURL: "http://sub", ExpiresAt: expiry, IsActive: true}
}
func seedPayment(t *testing.T, ctx context.Context, r PaymentRepo, _ string, user, invoice int64) {
	t.Helper()
	if err := r.Create(ctx, &model.Payment{ID: uuid.NewString(), Provider: "cryptobot", UserTgID: user, InvoiceID: fmt.Sprint(invoice), Amount: decimal.NewFromInt(10), Asset: "USDT", Status: "active", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}
func getSubscription(t *testing.T, ctx context.Context, p *pgxpool.Pool, id string) *model.Subscription {
	t.Helper()
	return mustSubscription(t, ctx, p, id)
}
func mustSubscription(t *testing.T, ctx context.Context, p *pgxpool.Pool, id string) *model.Subscription {
	t.Helper()
	s, err := scanSubscription(ctx, p, `SELECT `+subscriptionRead+` FROM subscriptions WHERE id=$1`, id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestUpgradeNativeSeven(t *testing.T) {
	ctx := t.Context()
	db, cleanup := integrationPool(t, ctx, testDSN(t), 7)
	defer cleanup()
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(tg_id) VALUES(1),(2);
 INSERT INTO servers(name,panel_url,api_secret) VALUES('controller','https://fixture','hidden');
 INSERT INTO subscriptions(user_tg_id,client_email,expires_at,is_active,status)
 SELECT tg_id,'business'||tg_id,'2028-03-26 01:00:00',tg_id=1,CASE WHEN tg_id=1 THEN 'active' ELSE 'expired' END FROM users;
 UPDATE subscriptions SET subscription_url='https://example.org/subscription/'||subscription_token;
 INSERT INTO node_clients(subscription_id,server_id,client_email,panel_client_id,status)
 SELECT id,1,'real'||user_tg_id,panel_client_id,CASE WHEN is_active THEN 'provisioned' ELSE 'revoking' END FROM subscriptions;
 INSERT INTO payments(user_tg_id,provider,invoice_id,amount,asset,status) VALUES(1,'cryptobot','123',1,'USDT','applied');
 INSERT INTO payment_applications(payment_id,subscription_id) SELECT payments.id,subscriptions.id FROM payments JOIN subscriptions USING(user_tg_id);
 CREATE TEMP TABLE before_upgrade AS SELECT subscription_token,subscription_url,expires_at,s.panel_client_id,n.client_email,n.status FROM subscriptions s JOIN node_clients n ON s.id=n.subscription_id`)
	for _, file := range []string{"00008_native_delivery.up.sql", "00009_settlement.up.sql"} {
		b, err := os.ReadFile("../../migrations/" + file)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(b))
	}
	var ok bool
	if err := db.QueryRow(ctx, `SELECT NOT EXISTS(TABLE before_upgrade EXCEPT SELECT subscription_token,subscription_url,expires_at,s.panel_client_id,n.client_email,n.status FROM subscriptions s JOIN node_clients n ON s.id=n.subscription_id WHERE period_start IS NULL AND validated_at IS NULL)
 AND (SELECT count(*) FROM payment_applications)=1`).Scan(&ok); err != nil || !ok {
		t.Fatal("upgrade changed identities", err)
	}
	j, err := (&DeliveryStore{DB: db}).Claim(ctx, false)
	if err != nil || j == nil || !j.Remove || j.Email != "real2" {
		t.Fatal("pending deletion lost", err)
	}
}

func TestUTCAndQueuePriority(t *testing.T) {
	ctx := t.Context()
	db, cleanup := integrationPool(t, ctx, testDSN(t), 9)
	defer cleanup()
	d := &DeliveryStore{DB: db}
	base := time.Now().UTC().AddDate(0, 0, 1)
	first := seedSubscription(t, ctx, db, 1, base)
	second := seedSubscription(t, ctx, db, 2, base)
	if _, err := db.Exec(ctx, `UPDATE node_clients SET next_sync_at=now()-interval '2 hours',delivered_revision=desired_revision,status='provisioned' WHERE subscription_id=$1`, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := Administer(ctx, db, second.ID, 1, "suspend", "test"); err != nil {
		t.Fatal(err)
	}
	j, err := d.Claim(ctx, false)
	if err != nil || j == nil || !j.Remove {
		t.Fatal("missed priority", err)
	}
	if _, err := db.Exec(ctx, "UPDATE node_clients SET lease_until=now()"); err != nil {
		t.Fatal(err)
	}
	j, err = d.Claim(ctx, true)
	if err != nil || j == nil || j.UUID != first.PanelClientID {
		t.Fatal("oldest work starved", err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO subscriptions(user_tg_id,client_email,expires_at) VALUES (1,'duplicate',now())"); err == nil {
		t.Fatal("duplicate current accepted")
	}
	pool, err := NewPostgres(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var zone string
	if err := pool.QueryRow(ctx, "SHOW timezone").Scan(&zone); err != nil || zone != "UTC" {
		t.Fatal("session zone", err)
	}
	start := time.Date(2026, 3, 28, 12, 0, 0, 0, time.FixedZone("local", 3600))
	sub := model.Subscription{ExpiresAt: start}
	sub.Renew(start, 1)
	if sub.ExpiresAt.Location() != time.UTC || sub.ExpiresAt.Sub(start) != 24*time.Hour {
		t.Fatal("renewal not UTC")
	}
}
