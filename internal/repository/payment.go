package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vpn-bot/internal/model"
)

type PaymentRepo interface {
	Create(context.Context, *model.Payment) error
	GetByID(context.Context, string) (*model.Payment, error)
	GetByInvoiceID(context.Context, int64) (*model.Payment, error)
	GetByProviderInvoiceID(context.Context, string, int64) (*model.Payment, error)
	// ClaimProcessing atomically moves an active payment to processing.  The
	// boolean is false when another delivery has already claimed or paid it.
	ClaimProcessing(context.Context, string, int64) (*model.Payment, bool, error)
	MarkPaid(context.Context, string) error
	ReleaseProcessing(context.Context, string) error
	ApplyConfirmedPayment(context.Context, string, int64, int, time.Time, *model.Subscription) (*model.PaymentApplication, bool, error)
	MarkAccessSync(context.Context, string, error) error
	Update(context.Context, *model.Payment) error
	Delete(context.Context, string) error
}

type paymentRepo struct{ db *pgxpool.Pool }

func NewPaymentRepo(db *pgxpool.Pool) PaymentRepo { return &paymentRepo{db: db} }

func (r *paymentRepo) Create(ctx context.Context, payment *model.Payment) error {
	_, err := r.db.Exec(ctx, `INSERT INTO payments (id, provider, user_tg_id, invoice_id, amount, asset, status, created_at, paid_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, payment.ID, payment.Provider, payment.UserTgID, payment.InvoiceID, payment.Amount, payment.Asset, payment.Status, payment.CreatedAt, payment.PaidAt)
	if err != nil {
		return fmt.Errorf("create payment: %w", err)
	}
	return nil
}

func (r *paymentRepo) GetByID(ctx context.Context, id string) (*model.Payment, error) {
	payment := &model.Payment{}
	err := r.db.QueryRow(ctx, `SELECT id, provider, user_tg_id, invoice_id, amount, asset, status, created_at, paid_at FROM payments WHERE id = $1`, id).Scan(&payment.ID, &payment.Provider, &payment.UserTgID, &payment.InvoiceID, &payment.Amount, &payment.Asset, &payment.Status, &payment.CreatedAt, &payment.PaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get payment: %w", err)
	}
	return payment, nil
}

func (r *paymentRepo) GetByInvoiceID(ctx context.Context, invoiceID int64) (*model.Payment, error) {
	return r.GetByProviderInvoiceID(ctx, "cryptobot", invoiceID)
}

func (r *paymentRepo) GetByProviderInvoiceID(ctx context.Context, provider string, invoiceID int64) (*model.Payment, error) {
	payment := &model.Payment{}
	err := r.db.QueryRow(ctx, `SELECT id, provider, user_tg_id, invoice_id, amount, asset, status, created_at, paid_at FROM payments WHERE provider=$1 AND invoice_id=$2`, provider, invoiceID).Scan(&payment.ID, &payment.Provider, &payment.UserTgID, &payment.InvoiceID, &payment.Amount, &payment.Asset, &payment.Status, &payment.CreatedAt, &payment.PaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get payment by invoice id: %w", err)
	}
	return payment, nil
}

func (r *paymentRepo) ClaimProcessing(ctx context.Context, provider string, invoiceID int64) (*model.Payment, bool, error) {
	p := &model.Payment{}
	err := r.db.QueryRow(ctx, `UPDATE payments SET status='processing' WHERE provider=$1 AND invoice_id=$2 AND status='active' RETURNING id, provider, user_tg_id, invoice_id, amount, asset, status, created_at, paid_at`, provider, invoiceID).Scan(&p.ID, &p.Provider, &p.UserTgID, &p.InvoiceID, &p.Amount, &p.Asset, &p.Status, &p.CreatedAt, &p.PaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("claim payment: %w", err)
	}
	return p, true, nil
}

func (r *paymentRepo) MarkPaid(ctx context.Context, id string) error {
	result, err := r.db.Exec(ctx, `UPDATE payments SET status='paid', paid_at=NOW() WHERE id=$1 AND status='processing'`, id)
	if err != nil {
		return fmt.Errorf("mark payment paid: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *paymentRepo) ReleaseProcessing(ctx context.Context, id string) error {
	result, err := r.db.Exec(ctx, `UPDATE payments SET status='active' WHERE id=$1 AND status='processing'`, id)
	if err != nil {
		return fmt.Errorf("release payment processing: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ApplyConfirmedPayment atomically turns one verified invoice into one
// subscription extension and one durable provisioning task. No panel call is
// made while this transaction is open.
func (r *paymentRepo) ApplyConfirmedPayment(ctx context.Context, provider string, invoiceID int64, days int, now time.Time, draft *model.Subscription) (*model.PaymentApplication, bool, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, false, fmt.Errorf("begin payment application: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var paymentID string
	var userID int64
	var status string
	err = tx.QueryRow(ctx, `SELECT id, user_tg_id, status FROM payments WHERE provider=$1 AND invoice_id=$2 FOR UPDATE`, provider, invoiceID).Scan(&paymentID, &userID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, ErrNotFound
	}
	if err != nil {
		return nil, false, fmt.Errorf("lock payment: %w", err)
	}
	app, err := scanApplication(ctx, tx, `SELECT pa.payment_id, s.`+subscriptionColumns+`, pa.create_client, pa.sync_status, pa.sync_attempts, COALESCE(pa.last_sync_error, '') FROM payment_applications pa JOIN subscriptions s ON s.id=pa.subscription_id WHERE pa.payment_id=$1`, paymentID)
	if err == nil {
		if err := tx.Commit(ctx); err != nil {
			return nil, false, fmt.Errorf("commit existing application: %w", err)
		}
		return app, false, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, false, err
	}
	if status != "active" {
		return nil, false, fmt.Errorf("payment %s is %q without application", paymentID, status)
	}

	sub, err := scanSubscription(ctx, tx, `SELECT `+subscriptionColumns+` FROM subscriptions WHERE user_tg_id=$1 ORDER BY is_active DESC, expires_at DESC LIMIT 1 FOR UPDATE`, userID)
	createClient := false
	if errors.Is(err, ErrNotFound) {
		if draft == nil {
			return nil, false, fmt.Errorf("prepare subscription draft")
		}
		if draft.UserTgID != userID {
			return nil, false, fmt.Errorf("subscription draft user does not match payment")
		}
		sub = draft
		if _, err = tx.Exec(ctx, `INSERT INTO subscriptions (`+subscriptionColumns+`,subscription_token,status,tariff_days) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'active',$11)`, sub.ID, sub.UserTgID, sub.ServerID, sub.ClientEmail, sub.PanelClientID, sub.SubID, sub.SubscriptionURL, sub.ExpiresAt, sub.IsActive, sub.SubscriptionToken, days); err != nil {
			return nil, false, fmt.Errorf("create subscription: %w", err)
		}
		createClient = true
	} else if err != nil {
		return nil, false, fmt.Errorf("lock subscription: %w", err)
	} else {
		base := sub.ExpiresAt
		if !base.After(now) {
			base = now
		}
		sub.ExpiresAt = base.AddDate(0, 0, days)
		sub.IsActive = true
		if _, err = tx.Exec(ctx, `UPDATE subscriptions SET expires_at=$1,is_active=TRUE,updated_at=NOW() WHERE id=$2`, sub.ExpiresAt, sub.ID); err != nil {
			return nil, false, fmt.Errorf("extend subscription: %w", err)
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE payments SET status='applied', paid_at=$1 WHERE id=$2`, now, paymentID); err != nil {
		return nil, false, fmt.Errorf("mark payment applied: %w", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO payment_applications(payment_id,subscription_id,create_client) VALUES($1,$2,$3)`, paymentID, sub.ID, createClient); err != nil {
		return nil, false, fmt.Errorf("record payment application: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, false, fmt.Errorf("commit payment application: %w", err)
	}
	return &model.PaymentApplication{PaymentID: paymentID, Subscription: *sub, CreateClient: createClient, SyncStatus: "pending"}, true, nil
}

func (r *paymentRepo) MarkAccessSync(ctx context.Context, paymentID string, syncErr error) error {
	if syncErr == nil {
		_, err := r.db.Exec(ctx, `UPDATE payment_applications SET sync_status='synced', sync_attempts=sync_attempts+1, last_sync_error=NULL, synced_at=NOW() WHERE payment_id=$1`, paymentID)
		if err != nil {
			return fmt.Errorf("mark access synced: %w", err)
		}
		return nil
	}
	_, err := r.db.Exec(ctx, `UPDATE payment_applications SET sync_status='retry', sync_attempts=sync_attempts+1, last_sync_error=$2 WHERE payment_id=$1`, paymentID, syncErr.Error())
	if err != nil {
		return fmt.Errorf("mark access sync retry: %w", err)
	}
	return nil
}

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func scanSubscription(ctx context.Context, q rowQuerier, query string, args ...any) (*model.Subscription, error) {
	s := &model.Subscription{}
	err := q.QueryRow(ctx, query, args...).Scan(&s.ID, &s.UserTgID, &s.ServerID, &s.ClientEmail, &s.PanelClientID, &s.SubID, &s.SubscriptionURL, &s.ExpiresAt, &s.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan subscription: %w", err)
	}
	return s, nil
}
func scanApplication(ctx context.Context, q rowQuerier, query string, args ...any) (*model.PaymentApplication, error) {
	a := &model.PaymentApplication{}
	err := q.QueryRow(ctx, query, args...).Scan(&a.PaymentID, &a.Subscription.ID, &a.Subscription.UserTgID, &a.Subscription.ServerID, &a.Subscription.ClientEmail, &a.Subscription.PanelClientID, &a.Subscription.SubID, &a.Subscription.SubscriptionURL, &a.Subscription.ExpiresAt, &a.Subscription.IsActive, &a.CreateClient, &a.SyncStatus, &a.SyncAttempts, &a.LastSyncError)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan payment application: %w", err)
	}
	return a, nil
}

func (r *paymentRepo) Update(ctx context.Context, payment *model.Payment) error {
	result, err := r.db.Exec(ctx, `UPDATE payments SET provider=$1, user_tg_id = $2, invoice_id = $3, amount = $4, asset = $5, status = $6, created_at = $7, paid_at = $8 WHERE id = $9`, payment.Provider, payment.UserTgID, payment.InvoiceID, payment.Amount, payment.Asset, payment.Status, payment.CreatedAt, payment.PaidAt, payment.ID)
	if err != nil {
		return fmt.Errorf("update payment: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *paymentRepo) Delete(ctx context.Context, id string) error {
	result, err := r.db.Exec(ctx, `DELETE FROM payments WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete payment: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
