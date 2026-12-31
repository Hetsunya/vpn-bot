package repository

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type SubRepo interface {
	ReadAccess(context.Context, int64, string) (*AccessRow, error)
	ExpireDue(context.Context, time.Time, int) (int, error)
	GetActiveCount(context.Context, time.Time) (int64, error)
}
type subRepo struct{ db *pgxpool.Pool }

func NewSubRepo(db *pgxpool.Pool) SubRepo { return &subRepo{db} }

const subscriptionColumns = `id,user_tg_id,server_id,client_email,panel_client_id,sub_id,subscription_url,expires_at,is_active`

const subscriptionRead = `id,user_tg_id,COALESCE(server_id,0),client_email,panel_client_id,COALESCE(sub_id,''),COALESCE(subscription_url,''),expires_at,is_active,subscription_token,status`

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
	e := r.db.QueryRow(c, `SELECT COUNT(*) FROM subscriptions WHERE is_active=TRUE AND NOT suspended AND expires_at>$1 AND status='active'`, n).Scan(&x)
	if e != nil {
		return 0, fmt.Errorf("count active subscriptions: %w", e)
	}
	return x, nil
}

type AccessRow struct {
	Active, Suspended, Safe, Pending   bool
	Until                              time.Time
	Start                              *time.Time
	Days                               int
	URL, Token, Snapshot, UUID, Policy string
}

// One statement gives the entitlement and the exact snapshot the reader may serve.
func (r *subRepo) ReadAccess(ctx context.Context, user int64, token string) (*AccessRow, error) {
	where := "s.user_tg_id=$1"
	var arg any = user
	if token != "" {
		where = "s.subscription_token=$1"
		arg = token
	}
	var a AccessRow
	err := r.db.QueryRow(ctx, `SELECT coalesce(s.is_active AND s.status='active' AND NOT s.suspended AND s.expires_at>timezone('UTC',now()),false),
 s.suspended,s.expires_at,s.period_start,coalesce(s.tariff_days,0),coalesce(s.subscription_url,''),s.subscription_token,
 coalesce(n.config_uri,''),s.panel_client_id,coalesce(n.catalog_id,''),
 coalesce(v.is_active AND n.panel_client_id=s.panel_client_id AND n.status IN ('pending','retry','provisioned')
 AND n.validated_at BETWEEN now()-interval '3 hours' AND now() AND n.delivered_until>now()
 AND n.delivered_revision BETWEEN 1 AND n.desired_revision AND n.revoked_at IS NULL,false),
 coalesce(n.desired_revision<>n.delivered_revision OR n.status<>'provisioned',true)
 FROM subscriptions s LEFT JOIN node_clients n ON n.subscription_id=s.id LEFT JOIN servers v ON v.id=n.server_id
 WHERE `+where+` ORDER BY s.is_active DESC,s.expires_at DESC,s.id LIMIT 1`, arg).Scan(&a.Active, &a.Suspended, &a.Until, &a.Start, &a.Days, &a.URL, &a.Token, &a.Snapshot, &a.UUID, &a.Policy, &a.Safe, &a.Pending)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}
