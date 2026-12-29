// Package migrate runs a forward-only migration chain on one PostgreSQL session.
package migrate

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"vpn-bot/internal/config"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type migration struct {
	version             int
	name, sql, checksum string
}

func discover(dir string) ([]migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	var files []migration
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".up.sql") {
			continue
		}
		prefix, desc, ok := strings.Cut(strings.TrimSuffix(name, ".up.sql"), "_")
		v, err := strconv.Atoi(prefix)
		if !ok || desc == "" || err != nil || v <= 0 || strings.HasPrefix(prefix, "+") {
			return nil, fmt.Errorf("invalid migration filename %s (expected N_description.up.sql)", name)
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		sql := strings.ReplaceAll(string(b), "\r\n", "\n")
		if strings.TrimSpace(sql) == "" {
			return nil, fmt.Errorf("empty migration %s", name)
		}
		files = append(files, migration{v, name, sql, fmt.Sprintf("%x", sha256.Sum256([]byte(sql)))})
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no migrations found in %s", dir)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].version < files[j].version })
	for i := 1; i < len(files); i++ {
		if files[i-1].version == files[i].version {
			return nil, fmt.Errorf("duplicate migration version: %s and %s", files[i-1].name, files[i].name)
		}
	}
	return files, nil
}

func Apply(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	return run(ctx, pool, dir, 0)
}

// Baseline only records a verified historical prefix. Applying the rest is a separate step.
func Baseline(ctx context.Context, pool *pgxpool.Pool, dir string, version int) error {
	if version <= 0 {
		return errors.New("baseline requires a positive version")
	}
	return run(ctx, pool, dir, version)
}

func run(ctx context.Context, pool *pgxpool.Pool, dir string, baseline int) (result error) {
	files, err := discover(dir)
	if err != nil {
		return err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration connection: %w", err)
	}
	// Session-level lock spans commits. Never return a possibly locked session to the pool.
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var unlocked bool
		err := conn.QueryRow(cleanup, "SELECT pg_advisory_unlock(918273645)").Scan(&unlocked)
		if err != nil || !unlocked {
			_ = conn.Hijack().Close(cleanup)
			if result == nil {
				result = fmt.Errorf("migration lock release failed (unlocked=%t, error=%v)", unlocked, err)
			}
			return
		}
		conn.Release()
	}()
	if _, err = conn.Exec(ctx, "SELECT pg_advisory_lock(918273645)"); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	var applied int
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var err error
		applied, err = history(ctx, tx, files, baseline)
		return err
	})
	if err != nil {
		return fmt.Errorf("migration history: %w", diagnostic(err))
	}
	if baseline != 0 {
		return nil
	}
	for _, f := range files[applied:] {
		err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if err := scope(ctx, tx); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, f.sql); err != nil {
				return err
			}
			return record(ctx, tx, f)
		})
		if err != nil {
			return fmt.Errorf("apply %s: %w", f.name, diagnostic(err))
		}
	}
	return nil
}

// Avoid resolving missing tables in a later search_path schema.
func scope(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT set_config('search_path', quote_ident(current_schema()), true)")
	return err
}

// PostgreSQL Detail can contain an entire failing row, including passwords.
func diagnostic(err error) error {
	var e *pgconn.PgError
	if errors.As(err, &e) {
		return fmt.Errorf("%s (SQLSTATE %s, position %d)", e.Message, e.Code, e.Position)
	}
	return err
}

func record(ctx context.Context, tx pgx.Tx, f migration) error {
	_, err := tx.Exec(ctx, "INSERT INTO schema_migrations(version,checksum) VALUES($1,$2)", f.name, f.checksum)
	return err
}

// Keep the original filename primary key and applied_at timestamps. Numeric
// versions come from filenames and must form a prefix of the ordered files.
func history(ctx context.Context, tx pgx.Tx, files []migration, baseline int) (int, error) {
	if err := scope(ctx, tx); err != nil {
		return 0, err
	}
	var exists, checksummed bool
	err := tx.QueryRow(ctx, `SELECT to_regclass('schema_migrations') IS NOT NULL,
 EXISTS (SELECT FROM pg_attribute WHERE attrelid=to_regclass('schema_migrations')
 AND attname='checksum' AND NOT attisdropped)`).Scan(&exists, &checksummed)
	if err != nil {
		return 0, err
	}
	switch {
	case !exists:
		_, err = tx.Exec(ctx, `CREATE TABLE schema_migrations (
 version text PRIMARY KEY, applied_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP, checksum text NOT NULL)`)
	case !checksummed:
		_, err = tx.Exec(ctx, "ALTER TABLE schema_migrations ADD COLUMN checksum text")
	}
	if err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, "SELECT version,checksum FROM schema_migrations")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	seen := map[string]*string{}
	for rows.Next() {
		var name string
		var sum *string
		if err := rows.Scan(&name, &sum); err != nil {
			return 0, err
		}
		if _, exists := seen[name]; exists {
			return 0, errors.New("duplicate schema_migrations row; repair migration history")
		}
		seen[name] = sum
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := len(seen)
	if n > len(files) {
		return 0, errors.New("more recorded versions than available files; restore the original migration directory")
	}
	legacy := false
	for _, f := range files[:n] {
		sum, ok := seen[f.name]
		if !ok {
			return 0, fmt.Errorf("history gap or renamed migration at %s; restore the original files", f.name)
		}
		if sum == nil {
			legacy = true
		} else if *sum != f.checksum {
			return 0, fmt.Errorf("checksum mismatch for %s; restore its original contents", f.name)
		}
	}
	if baseline != 0 && n != 0 {
		return 0, errors.New("baseline requires empty history; inspect schema_migrations")
	}
	// A lost suffix of the original history must not replay already-present DDL.
	verifyPrefix := n > 0 && n <= 5 && files[0].name == "00001_init_schema.up.sql"
	if n == 0 || legacy || verifyPrefix {
		if err := verifySchema(ctx, tx, files, n, baseline); err != nil {
			return 0, err
		}
	}
	if baseline != 0 || legacy {
		for _, m := range files[:max(n, baseline)] {
			if legacy {
				_, err = tx.Exec(ctx, "UPDATE schema_migrations SET checksum=$1 WHERE version=$2 AND checksum IS NULL", m.checksum, m.name)
			} else {
				err = record(ctx, tx, m)
			}
			if err != nil {
				return 0, fmt.Errorf("record baseline %s: %w", m.name, err)
			}
		}
	}
	if (exists && !checksummed) || legacy {
		_, err = tx.Exec(ctx, "ALTER TABLE schema_migrations ALTER COLUMN checksum SET NOT NULL")
	}
	return n, err
}

func FindDir() string {
	return filepath.Join(config.Root(), "migrations")
}
