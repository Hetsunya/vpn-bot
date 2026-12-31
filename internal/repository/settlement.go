package repository

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"vpn-bot/internal/payment"
)

type Settlements struct{ DB *pgxpool.Pool }

// An interrupted pass leaves a short retry delay, never a permanent claim.
func (s Settlements) Due(ctx context.Context, m payment.Method) ([]string, error) {
	rows, err := s.DB.Query(ctx, `WITH due AS (
 SELECT id FROM payments WHERE provider=$1 AND status IN ('active','expired') AND check_after<=now()
 AND NOT EXISTS(SELECT FROM settlement_review WHERE payment_id=payments.id AND resolved_at IS NULL)
 AND (status='active' OR coalesce(expires_at,created_at AT TIME ZONE 'UTC')>now()-interval '72 hours')
 ORDER BY check_after,id LIMIT 20 FOR UPDATE SKIP LOCKED)
 UPDATE payments p SET check_after=now()+interval '2 minutes' FROM due WHERE p.id=due.id RETURNING p.invoice_id`, m.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
func (s Settlements) Retry(ctx context.Context, id string, failed bool) error {
	_, err := s.DB.Exec(ctx, `UPDATE payments SET lookup_failures=CASE WHEN $2 THEN lookup_failures+1 ELSE 0 END,
 check_after=now()+CASE WHEN $2 THEN interval '1 minute'*power(2,least(lookup_failures,6))
 WHEN status='expired' THEN interval '6 hours' ELSE interval '3 minutes' END
 WHERE id=$1 AND status IN ('active','expired')`, id, failed)
	return err
}
func (s Settlements) Review(ctx context.Context, m payment.Method, invoice, reason string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO settlement_review(provider,account,invoice,reason,payment_id)
 VALUES($1,$2,$3,$4,(SELECT id FROM payments WHERE provider=$1 AND invoice_id=$3)) ON CONFLICT(provider,account,invoice,reason) DO UPDATE SET resolved_at=NULL WHERE settlement_review.resolved_at IS NOT NULL`, m.ID, m.Account, invoice, reason)
	return err
}
func (s Settlements) Cursor(ctx context.Context, m payment.Method) (int, error) {
	var offset int
	err := s.DB.QueryRow(ctx, `SELECT coalesce((SELECT page_offset FROM settlement_cursor WHERE provider=$1 AND account=$2),0)`, m.ID, m.Account).Scan(&offset)
	return offset, err
}
func (s Settlements) Advance(ctx context.Context, m payment.Method, next int) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO settlement_cursor VALUES($1,$2,$3) ON CONFLICT(provider,account) DO UPDATE SET page_offset=excluded.page_offset`, m.ID, m.Account, next)
	return err
}
func (s Settlements) Uncertain(ctx context.Context, m payment.Method) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO settlement_review(provider,account,invoice,reason,payment_id)
 SELECT provider,provider_account,invoice_id,'creation unknown',id FROM payments p
 WHERE provider=$1 AND (status='uncertain' OR (status='creating' AND created_at<timezone('UTC',now())-interval '1 minute'))
 AND NOT EXISTS(SELECT FROM settlement_review WHERE payment_id=p.id AND reason='creation unknown')
 LIMIT 50 ON CONFLICT DO NOTHING`, m.ID)
	return err
}

func (s Settlements) Blocked(ctx context.Context, id string) (bool, error) {
	var blocked bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payments WHERE id=$1 AND lookup_failures>0 AND check_after>now())
 OR EXISTS(SELECT FROM settlement_review WHERE payment_id=$1 AND resolved_at IS NULL)`, id).Scan(&blocked)
	return blocked, err
}
