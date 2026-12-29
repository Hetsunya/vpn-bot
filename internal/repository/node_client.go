package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"vpn-bot/internal/model"
)

type NodeClientRepo interface {
	Ensure(context.Context, *model.NodeClient) (*model.NodeClient, error)
	GetBySubscription(context.Context, string) ([]model.NodeClient, error)
	GetPending(context.Context, int) ([]model.NodeClient, error)
	UpdateSync(context.Context, *model.NodeClient, error, string) error
	MarkRevoking(context.Context, string) error
}

type nodeClientRepo struct{ db *pgxpool.Pool }

func NewNodeClientRepo(db *pgxpool.Pool) NodeClientRepo { return &nodeClientRepo{db: db} }

const nodeClientColumns = `id,subscription_id,server_id,client_email,panel_client_id,status,sync_attempts,COALESCE(last_sync_error,''),COALESCE(config_uri,''),provisioned_at,revoked_at`

func (r *nodeClientRepo) Ensure(ctx context.Context, n *model.NodeClient) (*model.NodeClient, error) {
	got, err := scanNodeClient(ctx, r.db, `INSERT INTO node_clients(subscription_id,server_id,client_email,panel_client_id,status) VALUES($1,$2,$3,$4,'pending') ON CONFLICT(subscription_id,server_id) DO UPDATE SET updated_at=NOW() RETURNING `+nodeClientColumns, n.SubscriptionID, n.ServerID, n.ClientEmail, n.PanelClientID)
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
	defer rows.Close()
	out := []model.NodeClient{}
	for rows.Next() {
		n, err := scanNodeClientRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate node clients: %w", err)
	}
	return out, nil
}
func (r *nodeClientRepo) GetPending(ctx context.Context, limit int) ([]model.NodeClient, error) {
	rows, err := r.db.Query(ctx, `SELECT `+nodeClientColumns+` FROM node_clients WHERE status IN ('pending','retry','revoking') ORDER BY updated_at LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("get pending node clients: %w", err)
	}
	defer rows.Close()
	out := []model.NodeClient{}
	for rows.Next() {
		n, err := scanNodeClientRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending node clients: %w", err)
	}
	return out, nil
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
	_, err := r.db.Exec(ctx, `UPDATE node_clients SET status=$1::varchar,sync_attempts=sync_attempts+1,last_sync_error=$2,config_uri=CASE WHEN $3='' THEN config_uri ELSE $3 END,provisioned_at=CASE WHEN $1='provisioned' THEN NOW() ELSE provisioned_at END,revoked_at=CASE WHEN $1='revoked' THEN NOW() ELSE revoked_at END,updated_at=NOW() WHERE id=$4`, status, msg, configURI, n.ID)
	if err != nil {
		return fmt.Errorf("update node client sync: %w", err)
	}
	return nil
}
func (r *nodeClientRepo) MarkRevoking(ctx context.Context, subscriptionID string) error {
	_, err := r.db.Exec(ctx, `UPDATE node_clients SET status='revoking',updated_at=NOW() WHERE subscription_id=$1 AND status IN ('pending','retry','provisioned')`, subscriptionID)
	if err != nil {
		return fmt.Errorf("mark node clients revoking: %w", err)
	}
	return nil
}

type nodeRow interface{ Scan(...any) error }

func scanNodeClient(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, query string, args ...any) (*model.NodeClient, error) {
	return scanNodeClientRow(q.QueryRow(ctx, query, args...))
}
func scanNodeClientRow(row nodeRow) (*model.NodeClient, error) {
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
