package repository

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
)

// Administer is called only from the local operator command. Never print the token.
func Administer(ctx context.Context, db *pgxpool.Pool, id string, actor int64, action, reason string) error {
	reason = strings.TrimSpace(reason)
	if actor <= 0 || len(reason) == 0 || len(reason) > 500 {
		return errors.New("actor and reason required")
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var held, replacing bool
		var token, link string
		err := tx.QueryRow(ctx, `SELECT s.suspended,s.subscription_token,coalesce(s.subscription_url,''),s.panel_client_id<>n.panel_client_id
 FROM subscriptions s JOIN node_clients n ON n.subscription_id=s.id WHERE s.id=$1 FOR UPDATE OF s,n`, id).Scan(&held, &token, &link, &replacing)
		if err != nil {
			return err
		}
		switch action {
		case "suspend", "restore":
			if held == (action == "suspend") {
				return errors.New("invalid suspension transition")
			}
			_, err = tx.Exec(ctx, "UPDATE subscriptions SET suspended=$1,updated_at=now() WHERE id=$2", !held, id)
		case "rotate-url", "replace-credentials":
			next := uuid.NewString()
			if strings.HasSuffix(link, "/subscription/"+token) {
				_, err = tx.Exec(ctx, "UPDATE subscriptions SET subscription_token=$1,subscription_url=$2,updated_at=now() WHERE id=$3", next, strings.TrimSuffix(link, token)+next, id)
			} else {
				// Historical URLs can refer to a different, private feed. The public route
				// has always been derived from PUBLIC_BASE_URL and subscription_token.
				_, err = tx.Exec(ctx, "UPDATE subscriptions SET subscription_token=$1,updated_at=now() WHERE id=$2", next, id)
			}
			if action == "replace-credentials" && err == nil {
				if replacing {
					return errors.New("replacement pending")
				}
				_, err = tx.Exec(ctx, "UPDATE subscriptions SET panel_client_id=gen_random_uuid() WHERE id=$1", id)
			}
		default:
			return errors.New("unknown subscription action")
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO subscription_actions(subscription_id,actor,action,reason) VALUES($1,$2,$3,$4)", id, actor, action, reason)
		return err
	})
}
