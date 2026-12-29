package repository

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReceiptStore deliberately doesn't reopen abandoned sends: Telegram may
// already have accepted the message even if no response reached this process.
type ReceiptStore struct{ DB *pgxpool.Pool }

func (r ReceiptStore) Pending(ctx context.Context) ([]string, error) {
	if _, err := r.DB.Exec(ctx, `UPDATE payment_receipts SET state='uncertain',updated_at=now()
 WHERE state='sending' AND updated_at<now()-interval '5 minutes'`); err != nil {
		return nil, err
	}
	rows, err := r.DB.Query(ctx, `SELECT payment_id FROM payment_receipts WHERE state='pending'
 AND available_at<=now() AND updated_at<now()-interval '30 seconds' ORDER BY available_at LIMIT 25`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (r ReceiptStore) Claim(ctx context.Context, id string) (bool, error) {
	tag, err := r.DB.Exec(ctx, `UPDATE payment_receipts SET state='sending',attempts=attempts+1,updated_at=now()
 WHERE payment_id=$1 AND state='pending' AND available_at<=now()`, id)
	return tag.RowsAffected() == 1, err
}

func (r ReceiptStore) Finish(ctx context.Context, id, state string, retrySeconds int) error {
	tag, err := r.DB.Exec(ctx, `UPDATE payment_receipts SET
 state=CASE WHEN $2='pending' AND attempts>=5 THEN 'failed' ELSE $2 END,
 available_at=now()+make_interval(secs=>greatest($3::int,60*power(2,least(attempts-1,5)))),
 updated_at=now() WHERE payment_id=$1 AND state='sending'`, id, state, retrySeconds)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return err
}
