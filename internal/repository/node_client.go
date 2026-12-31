package repository

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type DeliveryStore struct{ DB *pgxpool.Pool }
type Job struct {
	ID, Email, UUID, NativeID, Owner string
	ServerID                         int
	Revision                         int64
	Expiry                           time.Time
	Remove                           bool
	Failures                         int
}

var ErrSuperseded = errors.New("delivery intent or lease changed")

// Claim one due job. Expired leases are recovered without modifying paid intent.
// Reserve regular turns for oldest due work even during a revocation storm.
func (d *DeliveryStore) Claim(ctx context.Context, fair bool) (*Job, error) {
	j := Job{Owner: uuid.NewString()}
	err := d.DB.QueryRow(ctx, `WITH due AS (
 SELECT n.id,s.expires_at FROM node_clients n JOIN subscriptions s ON n.subscription_id=s.id
 JOIN servers v ON v.id=n.server_id AND v.is_active
 WHERE n.next_sync_at<=now() AND (n.lease_until IS NULL OR n.lease_until<=now())
 AND ((n.status IN ('revoking','revoked') AND (NOT s.is_active OR s.suspended OR s.panel_client_id<>n.panel_client_id))
 OR (n.status NOT IN ('revoking','revoked') AND s.is_active AND NOT s.suspended AND s.status='active'
 AND s.expires_at>timezone('UTC',now()) AND s.panel_client_id=n.panel_client_id))
 ORDER BY CASE WHEN $1 THEN 0 WHEN n.status='revoking' THEN 0 WHEN desired_revision<>delivered_revision THEN 1 ELSE 2 END,
 n.next_sync_at,n.id LIMIT 1 FOR UPDATE OF n SKIP LOCKED)
 UPDATE node_clients n SET lease_owner=$2,lease_until=now()+interval '2 minutes',sync_attempts=sync_attempts+1
 FROM due WHERE n.id=due.id RETURNING n.id,n.server_id,n.client_email,n.panel_client_id,coalesce(n.native_id,''),n.desired_revision,due.expires_at,n.status IN ('revoking','revoked'),n.consecutive_failures`, fair, j.Owner).Scan(&j.ID, &j.ServerID, &j.Email, &j.UUID, &j.NativeID, &j.Revision, &j.Expiry, &j.Remove, &j.Failures)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}
func (d *DeliveryStore) Current(ctx context.Context, j *Job) error {
	var ok bool
	err := d.DB.QueryRow(ctx, `SELECT EXISTS(SELECT FROM node_clients n JOIN subscriptions s ON s.id=n.subscription_id
 JOIN servers v ON v.id=n.server_id AND v.is_active
 WHERE n.id=$1 AND n.lease_owner=$2 AND n.desired_revision=$3 AND n.lease_until>clock_timestamp()+interval '20 seconds'
 AND ($4 OR (s.is_active AND s.status='active' AND NOT s.suspended AND s.expires_at>timezone('UTC',clock_timestamp()))))`, j.ID, j.Owner, j.Revision, j.Remove).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrSuperseded
	}
	return nil
}
func (d *DeliveryStore) Remember(ctx context.Context, j *Job, native string) error {
	tag, err := d.DB.Exec(ctx, `UPDATE node_clients SET native_id=$1 WHERE id=$2 AND lease_owner=$3 AND desired_revision=$4 AND native_id IS NULL`, native, j.ID, j.Owner, j.Revision)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrSuperseded
	}
	return nil
}

// Finish never overwrites newer intent. Even an uncertain delete must be
// followed by a fresh lookup. A replacement has a separate old-UUID delete pass.
func (d *DeliveryStore) Finish(ctx context.Context, j *Job, category, uri, policy string, delay time.Duration) error {
	return pgx.BeginFunc(ctx, d.DB, func(tx pgx.Tx) error {
		var current, owned, replace, active bool
		err := tx.QueryRow(ctx, `SELECT coalesce(n.desired_revision=$3 AND n.lease_until>clock_timestamp(),false),coalesce(n.lease_owner=$2,false),
 n.panel_client_id<>s.panel_client_id,s.is_active AND NOT s.suspended
 FROM node_clients n JOIN subscriptions s ON n.subscription_id=s.id WHERE n.id=$1 FOR UPDATE OF n`, j.ID, j.Owner, j.Revision).Scan(&current, &owned, &replace, &active)
		if err != nil {
			return err
		}
		if !owned || !current || category == "superseded" {
			_, err = tx.Exec(ctx, `UPDATE node_clients SET next_sync_at=now(),pending_since=coalesce(pending_since,now()),
 lease_owner=CASE WHEN $2 THEN NULL ELSE lease_owner END,lease_until=CASE WHEN $2 THEN NULL ELSE lease_until END WHERE id=$1`, j.ID, owned)
			return err
		}
		if category != "" {
			_, err = tx.Exec(ctx, `UPDATE node_clients SET lease_owner=NULL,lease_until=NULL,status=CASE WHEN $2 THEN 'revoking' ELSE 'retry' END,
 last_sync_error=$3,config_uri=CASE WHEN $3='transient' THEN config_uri END,
 consecutive_failures=consecutive_failures+1,pending_since=coalesce(pending_since,now()),
 next_sync_at=now()+$4::interval,updated_at=now() WHERE id=$1`, j.ID, j.Remove, category, delay)
			return err
		}
		if j.Remove {
			_, err = tx.Exec(ctx, `UPDATE node_clients n SET lease_owner=NULL,lease_until=NULL,
 status=CASE WHEN $2 THEN 'pending' ELSE 'revoked' END,panel_client_id=s.panel_client_id,
 native_id=CASE WHEN $3 THEN NULL ELSE native_id END,config_uri=NULL,validated_at=NULL,delivered_until=NULL,catalog_id=NULL,
 delivered_revision=CASE WHEN $2 THEN 0 ELSE desired_revision END,revoked_at=now(),last_sync_error=NULL,
 consecutive_failures=0,pending_since=CASE WHEN $2 THEN now() END,updated_at=now(),
 next_sync_at=CASE WHEN $2 THEN now() ELSE now()+interval '1 day' END
 FROM subscriptions s WHERE n.id=$1 AND s.id=n.subscription_id`, j.ID, replace && active, replace)
			return err
		}
		if uri == "" {
			return errors.New("empty delivery")
		}
		_, err = tx.Exec(ctx, `UPDATE node_clients SET lease_owner=NULL,lease_until=NULL,status='provisioned',config_uri=$2,
 validated_at=now(),delivered_until=$3,delivered_revision=desired_revision,catalog_id=$4,
 revoked_at=NULL,provisioned_at=now(),last_sync_error=NULL,consecutive_failures=0,pending_since=NULL,
 updated_at=now(),next_sync_at=now()+interval '1 hour' WHERE id=$1`, j.ID, uri, j.Expiry, policy)
		return err
	})
}
func (d *DeliveryStore) Oldest(ctx context.Context) (time.Duration, error) {
	var seconds float64
	err := d.DB.QueryRow(ctx, "SELECT coalesce(extract(epoch from now()-min(pending_since)),0) FROM node_clients WHERE pending_since IS NOT NULL").Scan(&seconds)
	return time.Duration(seconds * float64(time.Second)), err
}

func (d *DeliveryStore) SchedulePolicy(ctx context.Context, policy string) error {
	_, err := d.DB.Exec(ctx, `UPDATE node_clients SET next_sync_at=now(),pending_since=coalesce(pending_since,now())
 WHERE catalog_id IS DISTINCT FROM $1 AND status='provisioned'`, policy)
	return err
}
