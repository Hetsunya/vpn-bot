package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vpn-bot/internal/model"
)

type ServerRepo interface {
	Create(context.Context, *model.Server) error
	GetAll(context.Context) ([]model.Server, error)
	Locations(context.Context) ([]model.Server, error)
}
type serverRepo struct {
	db  *pgxpool.Pool
	key []byte
}

func NewServerRepo(db *pgxpool.Pool, key []byte) ServerRepo { return &serverRepo{db, key} }

func (r *serverRepo) Create(ctx context.Context, s *model.Server) error {
	// Reserve the identity first so no plaintext ever appears in a SQL parameter.
	if err := r.db.QueryRow(ctx, "SELECT nextval(pg_get_serial_sequence('servers','id'))").Scan(&s.ID); err != nil {
		return err
	}
	blob, err := (panelSecrets{URL: s.PanelURL, Username: s.PanelUsername, Password: s.PanelPassword}).seal(s.ID, r.key)
	if err != nil {
		return err
	}
	if s.InboundIDs == nil {
		s.InboundIDs = []int{}
	}
	_, err = r.db.Exec(ctx, `INSERT INTO servers(id,name,panel_url,api_secret,panel_credentials,inbound_ids,is_active) VALUES($1,$2,'','',$3,$4,$5)`, s.ID, s.Name, blob, s.InboundIDs, s.IsActive)
	return err
}

const serverSelect = "SELECT id,name,COALESCE(is_active,false),inbound_ids,panel_credentials FROM servers"

func (r *serverRepo) scan(row pgx.Row) (model.Server, error) {
	var s model.Server
	var blob []byte
	if err := row.Scan(&s.ID, &s.Name, &s.IsActive, &s.InboundIDs, &blob); err != nil {
		return s, err
	}
	var p panelSecrets
	if err := p.open(s.ID, r.key, blob); err != nil {
		return s, err
	}
	p.populate(&s)
	return s, nil
}
func (r *serverRepo) GetAll(ctx context.Context) ([]model.Server, error) {
	rows, err := r.db.Query(ctx, serverSelect+" ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.Server, error) { return r.scan(row) })
}

// Locations is the public read path. It never loads panel credentials.
func (r *serverRepo) Locations(ctx context.Context) ([]model.Server, error) {
	rows, err := r.db.Query(ctx, "SELECT id,name,is_active FROM servers WHERE is_active ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.Server, error) {
		var s model.Server
		err := row.Scan(&s.ID, &s.Name, &s.IsActive)
		return s, err
	})
}
