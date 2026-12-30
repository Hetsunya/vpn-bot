//go:build integration

package migrate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Each pool can only resolve objects in its own newly created schema.
func isolated(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN for isolated migration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	root, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(root.Close)
	schema := "migration_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	exec(t, ctx, root, "CREATE SCHEMA "+schema)
	t.Cleanup(func() { exec(t, context.Background(), root, "DROP SCHEMA "+schema+" CASCADE") })
	cfg := root.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return ctx, db
}

func exec(t *testing.T, ctx context.Context, p *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := p.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, ctx context.Context, p *pgxpool.Pool, sql string) {
	t.Helper()
	var ok bool
	if err := p.QueryRow(ctx, sql).Scan(&ok); err != nil || !ok {
		t.Fatalf("%s failed (%v)", sql, err)
	}
}

func requireError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected %q, got %v", want, err)
	}
}

func TestFreshAndRestart(t *testing.T) {
	ctx, p := isolated(t)
	dir := FindDir()
	if err := Apply(ctx, p, dir); err != nil {
		t.Fatal(err)
	}
	files, err := discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	check(t, ctx, p, fmt.Sprintf("SELECT count(*)=%d AND bool_and(length(checksum)=64) FROM schema_migrations", len(files)))
	exec(t, ctx, p, "INSERT INTO users(tg_id) VALUES(42); CREATE TABLE snapshot AS SELECT * FROM schema_migrations")
	if err := Apply(ctx, p, dir); err != nil {
		t.Fatal(err)
	}
	check(t, ctx, p, "SELECT EXISTS(SELECT FROM users WHERE tg_id=42) AND NOT EXISTS(TABLE snapshot EXCEPT TABLE schema_migrations)")
}

func TestLegacy(t *testing.T) {
	dir := FindDir()
	files, err := discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	for version := 1; version <= 5; version++ {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			ctx, p := isolated(t)
			for _, f := range files[:version] {
				exec(t, ctx, p, f.sql)
			}
			exec(t, ctx, p, "INSERT INTO users(tg_id) VALUES(42)")
			if version == 5 {
				exec(t, ctx, p, "INSERT INTO payments(user_tg_id,invoice_id,amount,asset,status) VALUES(42,1234567890123,1.25,'USDT','paid')")
				exec(t, ctx, p, "CREATE TABLE schema_migrations(version TEXT PRIMARY KEY, applied_at timestamp NOT NULL DEFAULT current_timestamp)")
			}
			requireError(t, Apply(ctx, p, dir), fmt.Sprintf("-baseline %d", version))
			requireError(t, Baseline(ctx, p, dir, version%5+1), "incompatible")
			if err := Baseline(ctx, p, dir, version); err != nil {
				t.Fatal(err)
			}
			check(t, ctx, p, fmt.Sprintf("SELECT count(*)=%d FROM schema_migrations", version))
			if err := Apply(ctx, p, dir); err != nil {
				t.Fatal(err)
			}
			check(t, ctx, p, "SELECT EXISTS(SELECT FROM users WHERE tg_id=42) AND to_regclass('node_clients') IS NOT NULL")
			if version == 5 {
				check(t, ctx, p, "SELECT count(*)=1 FROM payments WHERE user_tg_id=42 AND invoice_id='1234567890123' AND provider='cryptobot' AND amount=1.25 AND status='paid' AND duration_days IS NULL")
			}
		})
	}
	t.Run("previous runner", func(t *testing.T) {
		ctx, p := isolated(t)
		exec(t, ctx, p, "CREATE TABLE schema_migrations(version TEXT PRIMARY KEY, applied_at timestamp NOT NULL DEFAULT current_timestamp)")
		for _, f := range files[:4] {
			exec(t, ctx, p, f.sql)
			exec(t, ctx, p, "INSERT INTO schema_migrations VALUES($1,'2000-01-01')", f.name)
		}
		if err := Apply(ctx, p, dir); err != nil {
			t.Fatal(err)
		}
		check(t, ctx, p, "SELECT count(*)=4 FROM schema_migrations WHERE applied_at='2000-01-01' AND length(checksum)=64")
	})
	t.Run("partial", func(t *testing.T) {
		ctx, p := isolated(t)
		exec(t, ctx, p, "CREATE TABLE users(tg_id bigint PRIMARY KEY); INSERT INTO users VALUES(42)")
		requireError(t, Apply(ctx, p, dir), "incomplete")
		requireError(t, Baseline(ctx, p, dir, 1), "incompatible")
		check(t, ctx, p, "SELECT EXISTS(SELECT FROM users WHERE tg_id=42) AND to_regclass('schema_migrations') IS NULL AND to_regclass('servers') IS NULL")
	})
	t.Run("incompatible column", func(t *testing.T) {
		ctx, p := isolated(t)
		for _, f := range files[:5] {
			exec(t, ctx, p, f.sql)
		}
		exec(t, ctx, p, "ALTER TABLE users ALTER COLUMN username TYPE text")
		requireError(t, Baseline(ctx, p, dir, 5), "users.username")
	})
	t.Run("inconsistent history", func(t *testing.T) {
		ctx, p := isolated(t)
		for _, f := range files[:5] {
			exec(t, ctx, p, f.sql)
		}
		exec(t, ctx, p, "CREATE TABLE schema_migrations(version TEXT PRIMARY KEY, applied_at timestamp NOT NULL DEFAULT current_timestamp, checksum text NOT NULL)")
		for _, f := range files[:4] {
			exec(t, ctx, p, "INSERT INTO schema_migrations(version,checksum) VALUES($1,$2)", f.name, f.checksum)
		}
		requireError(t, Apply(ctx, p, dir), "incompatible")
		check(t, ctx, p, "SELECT count(*)=4 FROM schema_migrations")
	})
	t.Run("missing unique index", func(t *testing.T) {
		ctx, p := isolated(t)
		for _, f := range files[:5] {
			exec(t, ctx, p, f.sql)
		}
		exec(t, ctx, p, "DROP INDEX idx_subscriptions_token")
		requireError(t, Baseline(ctx, p, dir, 5), "idx_subscriptions_token")
	})
}

func TestConcurrentAndPending(t *testing.T) {
	ctx, p := isolated(t)
	dir := t.TempDir()
	write := func(name, sql string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("2_start.up.sql", "CREATE TABLE events(n int); INSERT INTO events VALUES(1); SELECT pg_sleep(0.1)")
	write("10_next.up.sql", "INSERT INTO events VALUES(2)")
	write("2_start.down.sql", "SELECT 1/0")
	done := make(chan error, 6)
	for i := 0; i < cap(done); i++ {
		go func() { done <- Apply(ctx, p, dir) }()
	}
	for i := 0; i < cap(done); i++ {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	check(t, ctx, p, "SELECT count(*)=2 AND sum(n)=3 FROM events")
	write("11_new.up.sql", "INSERT INTO events VALUES(4); SELECT 1/0")
	requireError(t, Apply(ctx, p, dir), "11_new.up.sql: division by zero")
	check(t, ctx, p, "SELECT count(*)=2 AND (SELECT count(*) FROM schema_migrations)=2 FROM events")
	write("11_new.up.sql", "INSERT INTO events VALUES(4)")
	if err := Apply(ctx, p, dir); err != nil {
		t.Fatal(err)
	}
	check(t, ctx, p, "SELECT count(*)=3 AND sum(n)=7 FROM events")
	write("10_next.up.sql", "INSERT INTO events VALUES(5)")
	write("12_blocked.up.sql", "INSERT INTO events VALUES(6)")
	requireError(t, Apply(ctx, p, dir), "checksum mismatch for 10_next.up.sql")
	check(t, ctx, p, "SELECT count(*)=3 AND sum(n)=7 FROM events")
}

func TestTrackedUpgradeToOperations(t *testing.T) {
	ctx, db := isolated(t)
	dir := FindDir()
	files, err := discover(dir)
	if err != nil || len(files) < 7 {
		t.Fatal("missing released history", err)
	}
	previous := t.TempDir()
	for _, m := range files[:6] {
		if err := os.WriteFile(filepath.Join(previous, m.name), []byte(m.sql), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Apply(ctx, db, previous); err != nil {
		t.Fatal(err)
	}
	exec(t, ctx, db, `CREATE TABLE snapshot AS TABLE schema_migrations;
 INSERT INTO users(tg_id) VALUES(42);
 INSERT INTO servers(name,panel_url,api_secret) VALUES('fixture','https://node.invalid','fixture');
 INSERT INTO subscriptions(user_tg_id,client_email,expires_at) VALUES(42,'fixture',now()+interval '1 day');
 INSERT INTO node_clients(subscription_id,server_id,client_email,panel_client_id,status)
 SELECT s.id,v.id,s.client_email,s.panel_client_id,'retry' FROM subscriptions s CROSS JOIN servers v;
 INSERT INTO payments(user_tg_id,provider,invoice_id,amount,asset,status) VALUES(42,'fixture','paid',1,'USD','applied');
 INSERT INTO payment_applications(payment_id,subscription_id) SELECT p.id,s.id FROM payments p CROSS JOIN subscriptions s`)
	for range 2 {
		if err := Apply(ctx, db, dir); err != nil {
			t.Fatal(err)
		}
		check(t, ctx, db, `SELECT (SELECT count(*) FROM snapshot)=6 AND NOT EXISTS(TABLE snapshot EXCEPT TABLE schema_migrations)
 AND EXISTS(SELECT FROM schema_migrations WHERE version='00007_operations.up.sql' AND length(checksum)=64)
 AND EXISTS(SELECT FROM servers WHERE panel_credentials IS NULL AND api_secret='fixture')
 AND EXISTS(SELECT FROM node_clients WHERE status='retry' AND consecutive_failures=0 AND next_sync_at<=now())
 AND EXISTS(SELECT FROM payment_applications) AND NOT EXISTS(SELECT FROM payment_receipts)`)
	}
}
