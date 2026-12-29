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
	RecentInvoice(context.Context, int64) (*model.Payment, error)

	Checkout(context.Context, *model.Payment, func() error) (*model.Payment, error)
	LeaveInvoice(context.Context, int64, int) error
	SetInvoiceMessage(context.Context, string, int64, int) error
	Expire(context.Context, string) error
	GetByProviderInvoiceID(context.Context, string, string) (*model.Payment, error)
	// ClaimProcessing atomically moves an active payment to processing.  The
	// boolean is false when another delivery has already claimed or paid it.
	ClaimProcessing(context.Context, string, string) (*model.Payment, bool, error)
	MarkPaid(context.Context, string) error
	ReleaseProcessing(context.Context, string) error
	ApplyConfirmedPayment(context.Context, string, string, int, time.Time, *model.Subscription) (*model.PaymentApplication, bool, error)
	MarkAccessSync(context.Context, string, error) error
	Update(context.Context, *model.Payment) error
	Delete(context.Context, string) error
}

type paymentRepo struct{ db *pgxpool.Pool }

func NewPaymentRepo(db *pgxpool.Pool) PaymentRepo { return &paymentRepo{db: db} }

const paymentFields = `id,provider,user_tg_id,invoice_id,amount,asset,status,created_at,paid_at,
 COALESCE(duration_days,0),COALESCE(pay_url,''),expires_at,COALESCE(invoice_message_id,0)`

func insertPayment(ctx context.Context, db rowQuerier, p *model.Payment) error {
	var id string
	return db.QueryRow(ctx, `INSERT INTO payments(id,provider,user_tg_id,invoice_id,amount,asset,status,created_at,paid_at,duration_days,pay_url,expires_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,0),$11,$12) RETURNING id`, p.ID, p.Provider, p.UserTgID, p.InvoiceID, p.Amount, p.Asset, p.Status, p.CreatedAt, p.PaidAt, p.DurationDays, p.PayURL, p.ExpiresAt).Scan(&id)
}
func (r *paymentRepo) Create(ctx context.Context, p *model.Payment) error {
	return insertPayment(ctx, r.db, p)
}
func readPayment(row pgx.Row) (*model.Payment, error) {
	p := &model.Payment{}
	err := row.Scan(&p.ID, &p.Provider, &p.UserTgID, &p.InvoiceID, &p.Amount, &p.Asset, &p.Status, &p.CreatedAt, &p.PaidAt, &p.DurationDays, &p.PayURL, &p.ExpiresAt, &p.MessageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}
func (r *paymentRepo) GetByID(ctx context.Context, id string) (*model.Payment, error) {
	return readPayment(r.db.QueryRow(ctx, "SELECT "+paymentFields+" FROM payments WHERE id=$1", id))
}

// Keep a recent invoice reachable even after its pay window closes. A buyer may
// have paid before expiry without a webhook reaching the bot.
func (r *paymentRepo) RecentInvoice(ctx context.Context, user int64) (*model.Payment, error) {
	return readPayment(r.db.QueryRow(ctx, `SELECT `+paymentFields+` FROM payments
 WHERE user_tg_id=$1 AND status='active' AND duration_days IS NOT NULL AND pay_url<>''
 AND created_at>timezone('utc',now())-interval '1 day'
 ORDER BY created_at DESC LIMIT 1`, user))
}
func (r *paymentRepo) GetByProviderInvoiceID(ctx context.Context, provider, id string) (*model.Payment, error) {
	return readPayment(r.db.QueryRow(ctx, "SELECT "+paymentFields+" FROM payments WHERE provider=$1 AND invoice_id=$2", provider, id))
}

// Serialize checkout per buyer across bot replicas. Only the bounded provider
// create call runs under this advisory lock, never subscription provisioning.
func (r *paymentRepo) Checkout(ctx context.Context, p *model.Payment, create func() error) (*model.Payment, error) {
	var result *model.Payment
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(7641,hashtext($1))", fmt.Sprint(p.UserTgID)); err != nil {
			return err
		}
		existing, err := readPayment(tx.QueryRow(ctx, `SELECT `+paymentFields+` FROM payments
 WHERE user_tg_id=$1 AND provider=$2 AND duration_days=$3 AND amount=$4 AND asset=$5
 AND status='active' AND pay_url<>'' AND created_at>timezone('utc',now())-interval '2 minutes'
 AND (expires_at IS NULL OR expires_at>now()) ORDER BY created_at DESC LIMIT 1`, p.UserTgID, p.Provider, p.DurationDays, p.Amount, p.Asset))
		if err == nil {
			result = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := create(); err != nil {
			return err
		}
		result = p
		return insertPayment(ctx, tx, p)
	})
	return result, err
}
func (r *paymentRepo) SetInvoiceMessage(ctx context.Context, id string, user int64, message int) error {
	_, err := r.db.Exec(ctx, "UPDATE payments SET invoice_message_id=$3 WHERE id=$1 AND user_tg_id=$2 AND status='active'", id, user, message)
	return err
}
func (r *paymentRepo) Expire(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, "UPDATE payments SET status='expired' WHERE id=$1 AND status='active'", id)
	return err
}

func (r *paymentRepo) ClaimProcessing(ctx context.Context, provider string, invoiceID string) (*model.Payment, bool, error) {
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
func (r *paymentRepo) ApplyConfirmedPayment(ctx context.Context, provider string, invoiceID string, days int, now time.Time, draft *model.Subscription) (*model.PaymentApplication, bool, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, false, fmt.Errorf("begin payment application: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var paymentID string
	var userID int64
	var status string
	// Navigation may have detached the invoice while provider lookup was in flight.
	var messageID int
	err = tx.QueryRow(ctx, `SELECT id, user_tg_id, status, COALESCE(invoice_message_id,0) FROM payments WHERE provider=$1 AND invoice_id=$2 FOR UPDATE`, provider, invoiceID).Scan(&paymentID, &userID, &status, &messageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, ErrNotFound
	}
	if err != nil {
		return nil, false, fmt.Errorf("lock payment: %w", err)
	}
	app, err := scanApplication(ctx, tx, `SELECT pa.payment_id, s.`+subscriptionRead+`, pa.create_client, pa.sync_status, pa.sync_attempts, COALESCE(pa.last_sync_error, '') FROM payment_applications pa JOIN subscriptions s ON s.id=pa.subscription_id WHERE pa.payment_id=$1`, paymentID)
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

	// Distinct invoices for a new user must also serialize before selecting a subscription.
	if _, err = tx.Exec(ctx, "SELECT tg_id FROM users WHERE tg_id=$1 FOR UPDATE", userID); err != nil {
		return nil, false, err
	}
	sub, err := scanSubscription(ctx, tx, `SELECT `+subscriptionRead+` FROM subscriptions WHERE user_tg_id=$1 ORDER BY is_active DESC, expires_at DESC LIMIT 1 FOR UPDATE`, userID)
	createClient := false
	if errors.Is(err, ErrNotFound) {
		if draft == nil {
			return nil, false, fmt.Errorf("prepare subscription draft")
		}
		if draft.UserTgID != userID {
			return nil, false, fmt.Errorf("subscription draft user does not match payment")
		}
		sub = draft
		if _, err = tx.Exec(ctx, `INSERT INTO subscriptions (`+subscriptionColumns+`,subscription_token,status,tariff_days) VALUES ($1,$2,NULLIF($3,0),$4,$5,$6,$7,$8,$9,$10,'active',$11)`, sub.ID, sub.UserTgID, sub.ServerID, sub.ClientEmail, sub.PanelClientID, sub.SubID, sub.SubscriptionURL, sub.ExpiresAt, sub.IsActive, sub.SubscriptionToken, days); err != nil {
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
		if _, err = tx.Exec(ctx, `UPDATE subscriptions SET expires_at=$1,is_active=TRUE,status='active',tariff_days=$3,updated_at=NOW() WHERE id=$2`, sub.ExpiresAt, sub.ID, days); err != nil {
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
	return &model.PaymentApplication{PaymentID: paymentID, InvoiceMessageID: messageID, Subscription: *sub, CreateClient: createClient, SyncStatus: "pending"}, true, nil
}

func (r *paymentRepo) MarkAccessSync(ctx context.Context, paymentID string, syncErr error) error {
	if syncErr == nil {
		_, err := r.db.Exec(ctx, `UPDATE payment_applications SET sync_status='synced', sync_attempts=sync_attempts+1, last_sync_error=NULL, synced_at=NOW() WHERE payment_id=$1`, paymentID)
		if err != nil {
			return fmt.Errorf("mark access synced: %w", err)
		}
		return nil
	}
	_, err := r.db.Exec(ctx, `UPDATE payment_applications SET sync_status='retry', sync_attempts=sync_attempts+1, last_sync_error=$2 WHERE payment_id=$1`, paymentID, "node synchronization pending")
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
func (r *paymentRepo) LeaveInvoice(ctx context.Context, user int64, message int) error {
	_, err := r.db.Exec(ctx, "UPDATE payments SET invoice_message_id=NULL WHERE user_tg_id=$1 AND invoice_message_id=$2 AND status='active'", user, message)
	return err
}
