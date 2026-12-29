package repository

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"vpn-bot/internal/model"
)

// The authenticated data binds credentials to the server ID. Preserve both
// password fields because legacy installations may use distinct values.
type panelSecrets struct{ URL, Username, Password, Legacy string }

func panelCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("PANEL_KEY must contain a base64-encoded random 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func panelAAD(id int) []byte { return []byte(fmt.Sprintf("servers/%d/v1", id)) }

func (p panelSecrets) seal(id int, key []byte) ([]byte, error) {
	aead, err := panelCipher(key)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	return aead.Seal(nil, nil, data, panelAAD(id)), nil
}

func (p *panelSecrets) open(id int, key, blob []byte) error {
	if blob == nil {
		return errors.New("plaintext server credentials detected: back up the database and run -encrypt-panels with PANEL_KEY")
	}
	aead, err := panelCipher(key)
	if err != nil {
		return err
	}
	raw, err := aead.Open(nil, nil, blob, panelAAD(id))
	if err != nil || json.Unmarshal(raw, p) != nil {
		return fmt.Errorf("cannot authenticate server %d credentials: check panel key and backup", id)
	}
	return nil
}

func (p panelSecrets) populate(s *model.Server) {
	s.PanelURL, s.PanelUsername, s.PanelPassword = p.URL, p.Username, p.Password
}

// EncryptPanels runs offline, after migrations. A wrong old key or a corrupt
// record rolls back every update. Re-running with the new key alone is safe.
func EncryptPanels(ctx context.Context, db *pgxpool.Pool, key, previous []byte) error {
	if _, err := panelCipher(key); err != nil {
		return err
	}
	if len(previous) == 0 {
		previous = key
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "LOCK TABLE servers IN EXCLUSIVE MODE"); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id,panel_url,panel_username,panel_password,api_secret,panel_credentials FROM servers ORDER BY id")
		if err != nil {
			return err
		}
		type record struct {
			id   int
			p    panelSecrets
			blob []byte
		}
		records, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (record, error) {
			var r record
			err := row.Scan(&r.id, &r.p.URL, &r.p.Username, &r.p.Password, &r.p.Legacy, &r.blob)
			return r, err
		})
		if err != nil {
			return err
		}
		for _, r := range records {
			if r.blob != nil {
				if err := r.p.open(r.id, previous, r.blob); err != nil {
					return err
				}
			}
			blob, err := r.p.seal(r.id, key)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE servers SET panel_credentials=$1,panel_url='',panel_username='',panel_password='',api_secret='' WHERE id=$2", blob, r.id); err != nil {
				return err
			}
		}
		return nil
	})
}
