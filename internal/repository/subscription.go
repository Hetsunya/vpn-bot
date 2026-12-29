package repository

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
	"vpn-bot/internal/model"
)

type SubRepo interface {
	GetLatestByUserID(context.Context, int64) (*model.Subscription, error)
	GetByToken(context.Context, string) (*model.Subscription, error)
	ExpireDue(context.Context, time.Time, int) (int, error)
	GetActiveCount(context.Context, time.Time) (int64, error)
}
type subRepo struct{ db *pgxpool.Pool }

func NewSubRepo(db *pgxpool.Pool) SubRepo { return &subRepo{db} }

const subscriptionColumns = `id,user_tg_id,server_id,client_email,panel_client_id,sub_id,subscription_url,expires_at,is_active`

const subscriptionRead = `id,user_tg_id,COALESCE(server_id,0),client_email,panel_client_id,COALESCE(sub_id,''),COALESCE(subscription_url,''),expires_at,is_active,subscription_token,status`

func (r *subRepo) GetLatestByUserID(c context.Context, id int64) (*model.Subscription, error) {
	return scanSubscription(c, r.db, `SELECT `+subscriptionRead+` FROM subscriptions WHERE user_tg_id=$1 ORDER BY is_active DESC,expires_at DESC LIMIT 1`, id)
}
func (r *subRepo) GetByToken(c context.Context, v string) (*model.Subscription, error) {
	return scanSubscription(c, r.db, `SELECT `+subscriptionRead+` FROM subscriptions WHERE subscription_token=$1 AND is_active=TRUE AND status='active' AND expires_at>NOW()`, v)
}

// Collect only IDs. Recheck each deadline under the row lock so a concurrent
// renewal wins over a stale scan. Each independent statement commits both
// the status and revocations, so one bad row cannot abort the rest.
func (r *subRepo) ExpireDue(ctx context.Context, now time.Time, limit int) (int, error) {
	rows, err := r.db.Query(ctx, `SELECT id FROM subscriptions WHERE is_active AND expires_at <= $1 ORDER BY expires_at,id LIMIT $2`, now, limit)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	count := 0
	var failures []error
	for _, id := range ids {
		if ctx.Err() != nil {
			return count, ctx.Err()
		}
		var expired bool
		err := r.db.QueryRow(ctx, `WITH expired AS (
 UPDATE subscriptions SET is_active=false,status='expired',updated_at=now()
 WHERE id=$1 AND is_active AND expires_at <= $2 RETURNING id
 ), queued AS (
 UPDATE node_clients SET status='revoking',next_sync_at=now(),consecutive_failures=0,updated_at=now()
 WHERE subscription_id IN (SELECT id FROM expired) AND status<>'revoked'
 ) SELECT EXISTS(SELECT FROM expired)`, id, now).Scan(&expired)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if expired {
			count++
		}
	}
	return count, errors.Join(failures...)
}

func (r *subRepo) GetActiveCount(c context.Context, n time.Time) (int64, error) {
	var x int64
	e := r.db.QueryRow(c, `SELECT COUNT(*) FROM subscriptions WHERE is_active=TRUE AND expires_at>$1 AND status='active'`, n).Scan(&x)
	if e != nil {
		return 0, fmt.Errorf("count active subscriptions: %w", e)
	}
	return x, nil
}
