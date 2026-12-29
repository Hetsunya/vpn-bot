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

type NodeJob struct {
	Client    model.NodeClient
	ExpiresAt time.Time
}

type NodeClientRepo interface {
	Ensure(context.Context, *model.NodeClient) (*model.NodeClient, error)
	GetBySubscription(context.Context, string) ([]model.NodeClient, error)
	GetPending(context.Context, int) ([]NodeJob, error)
	UpdateSync(context.Context, *model.NodeClient, error, string) error
	Claim(context.Context, *model.NodeClient, time.Time) (bool, error)
	ScheduleMissing(context.Context, int) (int, error)
	RefreshApplications(context.Context) error
}

type nodeClientRepo struct{ db *pgxpool.Pool }

func NewNodeClientRepo(db *pgxpool.Pool) NodeClientRepo { return &nodeClientRepo{db: db} }

const nodeClientColumns = `id,subscription_id,server_id,client_email,panel_client_id,status,sync_attempts,COALESCE(last_sync_error,''),COALESCE(config_uri,''),provisioned_at,revoked_at`

func (r *nodeClientRepo) Ensure(ctx context.Context, n *model.NodeClient) (*model.NodeClient, error) {
	got, err := scanNodeClientRow(r.db.QueryRow(ctx, `INSERT INTO node_clients(subscription_id,server_id,client_email,panel_client_id,status) VALUES($1,$2,$3,$4,'pending') ON CONFLICT(subscription_id,server_id) DO UPDATE SET updated_at=NOW() RETURNING `+nodeClientColumns, n.SubscriptionID, n.ServerID, n.ClientEmail, n.PanelClientID))
	if err != nil {
		return nil, fmt.Errorf("ensure node client: %w", err)
	}
	return got, nil
}
func (r *nodeClientRepo) GetBySubscription(ctx context.Context, subscriptionID string) ([]model.NodeClient, error) {
	rows, err := r.db.Query(ctx, `SELECT `+nodeClientColumns+` FROM node_clients WHERE subscription_id=$1 ORDER BY server_id`, subscriptionID)
	if err != nil {
		return nil, fmt.Errorf("get node clients: %w", err)
	}
	return pgx.CollectRows(rows, collectNode)
}

func collectNode(row pgx.CollectableRow) (model.NodeClient, error) {
	n, err := scanNodeClientRow(row)
	if err != nil {
		return model.NodeClient{}, err
	}
	return *n, nil
}

func (r *nodeClientRepo) GetPending(ctx context.Context, limit int) ([]NodeJob, error) {
	rows, err := r.db.Query(ctx, `SELECT n.id,n.subscription_id,n.server_id,n.client_email,n.panel_client_id,n.status,n.sync_attempts,s.expires_at
 FROM node_clients n JOIN subscriptions s ON s.id=n.subscription_id JOIN servers v ON v.id=n.server_id
 WHERE n.status<>'revoked' AND n.next_sync_at<=now() AND (
 (n.status='revoking' AND NOT s.is_active) OR
 (n.status<>'revoking' AND v.is_active AND s.is_active AND s.status='active' AND s.expires_at>now()))
 ORDER BY n.next_sync_at,n.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (NodeJob, error) {
		var j NodeJob
		n := &j.Client
		err := row.Scan(&n.ID, &n.SubscriptionID, &n.ServerID, &n.ClientEmail, &n.PanelClientID, &n.Status, &n.SyncAttempts, &j.ExpiresAt)
		return j, err
	})
}

// Claim leases one attempt without holding a transaction across HTTP calls.
// Expiry and renewal can supersede an in-flight job.
func (r *nodeClientRepo) Claim(ctx context.Context, n *model.NodeClient, expiry time.Time) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE node_clients n SET next_sync_at=now()+interval '3 minutes',sync_attempts=sync_attempts+1
 FROM subscriptions s WHERE n.id=$1 AND n.subscription_id=s.id AND s.expires_at=$2 AND n.status=$3 AND n.sync_attempts=$4
 AND n.next_sync_at<=now() AND ((n.status='revoking' AND NOT s.is_active) OR
 (n.status NOT IN ('revoking','revoked') AND s.is_active AND s.status='active' AND s.expires_at>now()
 AND EXISTS (SELECT 1 FROM servers v WHERE v.id=n.server_id AND v.is_active)))`, n.ID, expiry, n.Status, n.SyncAttempts)
	if tag.RowsAffected() == 1 {
		n.SyncAttempts++
		return true, nil
	}
	return false, err
}

func (r *nodeClientRepo) UpdateSync(ctx context.Context, n *model.NodeClient, syncErr error, configURI string) error {
	status := "provisioned"
	if n.Status == "revoking" {
		status = "revoked"
	}
	var msg any
	if syncErr != nil {
		status = "retry"
		if n.Status == "revoking" {
			status = "revoking"
		}
		msg = syncErr.Error()
	}
	tag, err := r.db.Exec(ctx, `UPDATE node_clients SET status=$1::varchar,last_sync_error=$2,
 config_uri=CASE WHEN $3='' THEN config_uri ELSE $3 END,
 provisioned_at=CASE WHEN $1='provisioned' THEN now() ELSE provisioned_at END,
 revoked_at=CASE WHEN $1='revoked' THEN now() WHEN $1='provisioned' THEN NULL ELSE revoked_at END,
 next_sync_at=now()+CASE WHEN $2::text IS NULL THEN interval '1 hour'
 WHEN $2='configuration' THEN interval '6 hours'
 ELSE interval '1 minute' * least(60,power(2,least(consecutive_failures,6))) END,
 consecutive_failures=CASE WHEN $2 IS NULL THEN 0 ELSE consecutive_failures+1 END,updated_at=now()
 WHERE id=$4 AND status=$5 AND sync_attempts=$6 AND next_sync_at>now()`, status, msg, configURI, n.ID, n.Status, n.SyncAttempts)
	if err == nil && tag.RowsAffected() == 0 {
		return errors.New("node operation superseded")
	}
	return err
}

func (r *nodeClientRepo) ScheduleMissing(ctx context.Context, limit int) (int, error) {
	tag, err := r.db.Exec(ctx, `INSERT INTO node_clients(subscription_id,server_id,client_email,panel_client_id)
 SELECT s.id,v.id,'sub_'||s.id::text||'_n'||v.id,s.panel_client_id
 FROM subscriptions s CROSS JOIN servers v
 WHERE s.is_active AND s.status='active' AND s.expires_at>now() AND v.is_active
 AND NOT EXISTS (SELECT 1 FROM node_clients n WHERE n.subscription_id=s.id AND n.server_id=v.id)
 ORDER BY s.id,v.id LIMIT $1 ON CONFLICT(subscription_id,server_id) DO NOTHING`, limit)
	return int(tag.RowsAffected()), err
}

// Applications describe current access for a live subscription. Keep expired history intact.
func (r *nodeClientRepo) RefreshApplications(ctx context.Context) error {
	_, err := r.db.Exec(ctx, `WITH access AS (
 SELECT s.id,CASE WHEN count(v.id)>0 AND count(v.id)=count(n.id) THEN 'synced' ELSE 'retry' END AS state
 FROM subscriptions s LEFT JOIN servers v ON v.is_active
 LEFT JOIN node_clients n ON n.subscription_id=s.id AND n.server_id=v.id AND n.status='provisioned' AND n.config_uri IS NOT NULL
 WHERE s.is_active AND s.status='active' AND s.expires_at>now() GROUP BY s.id)
 UPDATE payment_applications p SET sync_status=a.state,
 last_sync_error=CASE WHEN a.state='retry' THEN 'node synchronization pending' END,
 synced_at=CASE WHEN a.state='synced' THEN now() END
 FROM access a WHERE p.subscription_id=a.id AND p.sync_status<>a.state`)
	return err
}

func scanNodeClientRow(row pgx.Row) (*model.NodeClient, error) {
	n := &model.NodeClient{}
	err := row.Scan(&n.ID, &n.SubscriptionID, &n.ServerID, &n.ClientEmail, &n.PanelClientID, &n.Status, &n.SyncAttempts, &n.LastSyncError, &n.ConfigURI, &n.ProvisionedAt, &n.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan node client: %w", err)
	}
	return n, nil
}
