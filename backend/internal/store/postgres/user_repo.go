package pgstore

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepo struct {
	db *pgxpool.Pool
}

func NewUserRepo(db *pgxpool.Pool) *UserRepo {
	return &UserRepo{db: db}
}

func (r *UserRepo) UpdateEloTx(ctx context.Context, tx pgx.Tx, userID string, elo int) error {
	_, err := tx.Exec(ctx, `UPDATE users SET elo = $1 WHERE id = $2`, elo, userID)
	return err
}
