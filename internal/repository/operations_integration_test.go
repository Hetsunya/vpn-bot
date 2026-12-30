//go:build integration

package repository

import (
	"bytes"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"vpn-bot/internal/model"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN")
	}
	return dsn
}

func TestUpgradeAndRotatePanelSecrets(t *testing.T) {
	ctx := t.Context()
	db, cleanup := integrationPool(t, ctx, testDSN(t), 6)
	defer cleanup()
	if _, err := db.Exec(ctx, `INSERT INTO servers(name,panel_url,panel_username,panel_password,api_secret)
 VALUES('old','https://node.example/secret','ops','mock-password','legacy')`); err != nil {
		t.Fatal(err)
	}
	sql, err := os.ReadFile("../../migrations/00007_operations.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}
	key := bytes.Repeat([]byte{1}, 32)
	next := bytes.Repeat([]byte{2}, 32)
	repo := NewServerRepo(db, key)
	if _, err := repo.GetAll(ctx); err == nil {
		t.Fatal("plaintext accepted")
	}
	if err := EncryptPanels(ctx, db, key, nil); err != nil {
		t.Fatal(err)
	}
	var blob []byte
	if err := db.QueryRow(ctx, `SELECT panel_credentials FROM servers WHERE panel_url||panel_username||panel_password||api_secret=''`).Scan(&blob); err != nil || bytes.Contains(blob, []byte("mock-password")) {
		t.Fatal("plaintext not converted", err)
	}
	var decoded panelSecrets
	if decoded.open(1, key, blob) != nil || decoded.Legacy != "legacy" || decoded.Password != "mock-password" {
		t.Fatal("lost legacy data")
	}
	if decoded.open(2, key, blob) == nil {
		t.Fatal("credential swap accepted")
	}
	blob[0] ^= 1
	if decoded.open(1, key, blob) == nil {
		t.Fatal("tampered record accepted")
	}
	if err := repo.Create(ctx, &model.Server{Name: "new", PanelURL: "https://other.example", PanelPassword: "test", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	if err := EncryptPanels(ctx, db, next, next); err == nil {
		t.Fatal("wrong key accepted")
	}
	if servers, err := repo.GetAll(ctx); err != nil || len(servers) != 2 {
		t.Fatal("rotation changed rows on failure", err)
	}
	if err := EncryptPanels(ctx, db, next, key); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetAll(ctx); err == nil {
		t.Fatal("old key still accepted")
	}
	current := NewServerRepo(db, next)
	servers, err := current.GetAll(ctx)
	if err != nil || servers[0].PanelPassword != "mock-password" || servers[1].PanelPassword != "test" {
		t.Fatal("rotation failed", err)
	}
	names, err := current.Locations(ctx)
	if err != nil || len(names) != 2 || names[0].PanelURL != "" || names[1].PanelPassword != "" {
		t.Fatal("public query exposed secrets", err)
	}
}

func TestReceiptsAtomicClaimAndRecovery(t *testing.T) {
	ctx := t.Context()
	db, cleanup := integrationPool(t, ctx, testDSN(t), 7)
	defer cleanup()
	repo := NewPaymentRepo(db)
	now := time.Now().UTC().Truncate(time.Microsecond)
	seedSubscription(t, ctx, db, 1, now)
	seedPayment(t, ctx, repo, "", 1, 101)
	store := ReceiptStore{db}
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec("ALTER TABLE payment_receipts ADD CONSTRAINT blocked CHECK(false)")
	if _, _, err := repo.ApplyConfirmedPayment(ctx, "cryptobot", "101", 30, now, nil); err == nil {
		t.Fatal("enqueue failure ignored")
	}
	exec("ALTER TABLE payment_receipts DROP CONSTRAINT blocked")
	app, won, err := repo.ApplyConfirmedPayment(ctx, "cryptobot", "101", 30, now, nil)
	if err != nil || !won || !app.Subscription.ExpiresAt.Equal(now.Truncate(time.Microsecond).AddDate(0, 0, 30)) {
		t.Fatal("payment not rolled back", err)
	}
	id := app.PaymentID
	exec("UPDATE payment_receipts SET updated_at=now()-interval '1 minute'")
	ids, err := store.Pending(ctx)
	if err != nil || len(ids) != 1 || ids[0] != id {
		t.Fatal("committed work not recovered", err)
	}
	var winners atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			ok, err := store.Claim(ctx, id)
			if err != nil {
				t.Error(err)
			}
			if ok {
				winners.Add(1)
			}
		})
	}
	wg.Wait()
	if winners.Load() != 1 {
		t.Fatal("receipt race")
	}
	if err := store.Finish(ctx, id, "pending", 120); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.Claim(ctx, id); ok || err != nil {
		t.Fatal("ignored backoff", err)
	}
	exec("UPDATE payment_receipts SET available_at=now()")
	if ok, err := store.Claim(ctx, id); !ok || err != nil {
		t.Fatal("retry not claimed", err)
	}
	exec("UPDATE payment_receipts SET updated_at=now()-interval '6 minutes'")
	if ids, err := store.Pending(ctx); err != nil || len(ids) != 0 {
		t.Fatal("replayed ambiguous send", err)
	}
	var state string
	if err := db.QueryRow(ctx, "SELECT state FROM payment_receipts").Scan(&state); err != nil || state != "uncertain" {
		t.Fatal(state, err)
	}
}
func TestExpirationBatchContinuesAfterRowFailure(t *testing.T) {
	ctx := t.Context()
	db, cleanup := integrationPool(t, ctx, testDSN(t), 7)
	defer cleanup()
	now := time.Now().UTC()
	first := seedSubscription(t, ctx, db, 1, now.Add(-3*time.Hour))
	second := seedSubscription(t, ctx, db, 2, now.Add(-2*time.Hour))
	third := seedSubscription(t, ctx, db, 3, now.Add(-time.Hour))
	if _, err := db.Exec(ctx, "ALTER TABLE subscriptions ADD CONSTRAINT broken CHECK(user_tg_id<>1 OR is_active)"); err != nil {
		t.Fatal(err)
	}
	count, err := NewSubRepo(db).ExpireDue(ctx, now, 2)
	if count != 1 || err == nil {
		t.Fatal("expected one isolated failure", count, err)
	}
	if !getSubscription(t, ctx, db, first.ID).IsActive || getSubscription(t, ctx, db, second.ID).IsActive || !getSubscription(t, ctx, db, third.ID).IsActive {
		t.Fatal("batch limit or atomicity violated")
	}
}

func TestNodeLeaseCannotOverwriteRenewal(t *testing.T) {
	ctx := t.Context()
	db, cleanup := integrationPool(t, ctx, testDSN(t), 7)
	defer cleanup()
	now := time.Now().UTC().Truncate(time.Microsecond)
	sub := seedSubscription(t, ctx, db, 1, now.Add(-time.Hour))
	nodes := NewNodeClientRepo(db)
	if _, err := nodes.Ensure(ctx, &model.NodeClient{SubscriptionID: sub.ID, ServerID: sub.ServerID, ClientEmail: sub.ClientEmail, PanelClientID: sub.PanelClientID}); err != nil {
		t.Fatal(err)
	}
	if count, err := NewSubRepo(db).ExpireDue(ctx, now, 1); err != nil || count != 1 {
		t.Fatal("expiry failed", err)
	}
	due, err := nodes.GetPending(ctx, 1)
	if err != nil || len(due) != 1 {
		t.Fatal("missing revoke job", err)
	}
	job := due[0]
	if ok, err := nodes.Claim(ctx, &job.Client, job.ExpiresAt); err != nil || !ok {
		t.Fatal("claim failed", err)
	}
	if ok, err := nodes.Claim(ctx, &due[0].Client, job.ExpiresAt); err != nil || ok {
		t.Fatal("duplicate claim", err)
	}
	repo := NewPaymentRepo(db)
	seedPayment(t, ctx, repo, "", 1, 101)
	if _, won, err := repo.ApplyConfirmedPayment(ctx, "cryptobot", "101", 30, now, nil); err != nil || !won {
		t.Fatal("renewal", err)
	}
	if err := nodes.UpdateSync(ctx, &job.Client, nil, ""); err == nil {
		t.Fatal("stale revoke accepted")
	}
	retry, err := nodes.GetPending(ctx, 1)
	if err != nil || len(retry) != 1 || retry[0].Client.Status != "pending" || !retry[0].ExpiresAt.Equal(now.AddDate(0, 0, 30)) {
		t.Fatal("missing renewed job", err)
	}
}
