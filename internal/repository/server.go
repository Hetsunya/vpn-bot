package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vpn-bot/internal/model"
)

type ServerRepo interface {
	Create(context.Context, *model.Server) error
	GetByID(context.Context, int) (*model.Server, error)
	GetAll(context.Context) ([]model.Server, error)
	GetLeastLoaded(context.Context) (*model.Server, error)
	Update(context.Context, *model.Server) error
	Delete(context.Context, int) error
}

type serverRepo struct{ db *pgxpool.Pool }

func NewServerRepo(db *pgxpool.Pool) ServerRepo { return &serverRepo{db: db} }

func (r *serverRepo) Create(ctx context.Context, server *model.Server) error {
	inbounds, err := json.Marshal(server.InboundIDs)
	if err != nil {
		return fmt.Errorf("encode inbound ids: %w", err)
	}
	err = r.db.QueryRow(ctx, `INSERT INTO servers (name,panel_url,api_secret,panel_username,panel_password,inbound_ids,is_active) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, server.Name, server.PanelURL, server.APISecret, server.PanelUsername, server.PanelPassword, inbounds, server.IsActive).Scan(&server.ID)
	if err != nil {
		return fmt.Errorf("create server: %w", err)
	}
	return nil
}

func (r *serverRepo) GetByID(ctx context.Context, id int) (*model.Server, error) {
	server := &model.Server{}
	err := r.db.QueryRow(ctx, `SELECT id,name,panel_url,api_secret,panel_username,panel_password,inbound_ids,is_active FROM servers WHERE id=$1`, id).Scan(&server.ID, &server.Name, &server.PanelURL, &server.APISecret, &server.PanelUsername, &server.PanelPassword, &server.InboundIDs, &server.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get server: %w", err)
	}
	return server, nil
}

func (r *serverRepo) GetAll(ctx context.Context) ([]model.Server, error) {
	rows, err := r.db.Query(ctx, `SELECT id,name,panel_url,api_secret,panel_username,panel_password,inbound_ids,is_active FROM servers ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("get servers: %w", err)
	}
	defer rows.Close()
	servers := make([]model.Server, 0)
	for rows.Next() {
		var server model.Server
		if err := rows.Scan(&server.ID, &server.Name, &server.PanelURL, &server.APISecret, &server.PanelUsername, &server.PanelPassword, &server.InboundIDs, &server.IsActive); err != nil {
			return nil, fmt.Errorf("scan server: %w", err)
		}
		servers = append(servers, server)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate servers: %w", err)
	}
	return servers, nil
}

func (r *serverRepo) GetLeastLoaded(ctx context.Context) (*model.Server, error) {
	server := &model.Server{}
	err := r.db.QueryRow(ctx, `
		SELECT s.id,s.name,s.panel_url,s.api_secret,s.panel_username,s.panel_password,s.inbound_ids,s.is_active
		FROM servers AS s
		LEFT JOIN subscriptions AS sub
			ON sub.server_id = s.id
			AND sub.is_active = TRUE
			AND sub.expires_at > NOW()
		WHERE s.is_active = TRUE
		GROUP BY s.id
		ORDER BY COUNT(sub.id), s.id
		LIMIT 1`,
	).Scan(&server.ID, &server.Name, &server.PanelURL, &server.APISecret, &server.PanelUsername, &server.PanelPassword, &server.InboundIDs, &server.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get least loaded server: %w", err)
	}
	return server, nil
}

func (r *serverRepo) Update(ctx context.Context, server *model.Server) error {
	inbounds, err := json.Marshal(server.InboundIDs)
	if err != nil {
		return fmt.Errorf("encode inbound ids: %w", err)
	}
	result, err := r.db.Exec(ctx, `UPDATE servers SET name=$1,panel_url=$2,api_secret=$3,panel_username=$4,panel_password=$5,inbound_ids=$6,is_active=$7 WHERE id=$8`, server.Name, server.PanelURL, server.APISecret, server.PanelUsername, server.PanelPassword, inbounds, server.IsActive, server.ID)
	if err != nil {
		return fmt.Errorf("update server: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *serverRepo) Delete(ctx context.Context, id int) error {
	result, err := r.db.Exec(ctx, `DELETE FROM servers WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete server: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
