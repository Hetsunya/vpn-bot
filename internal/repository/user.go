package repository

import (
	"context"

	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"vpn-bot/internal/model"
)

type UserRepo interface {
	Create(context.Context, *model.User) error
	GetTotal(context.Context) (int64, error)
}

type userRepo struct{ db *pgxpool.Pool }

func NewUserRepo(db *pgxpool.Pool) UserRepo { return &userRepo{db: db} }

func (r *userRepo) Create(ctx context.Context, user *model.User) error {
	_, err := r.db.Exec(ctx, `INSERT INTO users (tg_id, username, created_at) VALUES ($1, $2, $3) ON CONFLICT (tg_id) DO NOTHING`, user.TgID, user.Username, user.CreatedAt)
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

func (r *userRepo) GetTotal(ctx context.Context) (int64, error) {
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return total, nil
}
