package pgstore

import (
	"context"
	"encoding/json"

	"cs-term-fighter/backend/internal/battle"
	"github.com/jackc/pgx/v5/pgxpool"
)

type BattleRepo struct {
	db       *pgxpool.Pool
	userRepo *UserRepo
}

func NewBattleRepo(db *pgxpool.Pool, userRepo *UserRepo) *BattleRepo {
	return &BattleRepo{db: db, userRepo: userRepo}
}

func (r *BattleRepo) PersistCompletion(ctx context.Context, state *battle.BattleState, reason string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := r.userRepo.UpdateEloTx(ctx, tx, state.PlayerA.PlayerID, state.PlayerA.CurrentElo); err != nil {
		return err
	}
	if err := r.userRepo.UpdateEloTx(ctx, tx, state.PlayerB.PlayerID, state.PlayerB.CurrentElo); err != nil {
		return err
	}

	meta, _ := json.Marshal(map[string]any{
		"reason": reason,
		"turns":  state.Turn,
		"elo": map[string]any{
			"playerA": map[string]int{"before": state.PlayerA.StartingElo, "after": state.PlayerA.CurrentElo},
			"playerB": map[string]int{"before": state.PlayerB.StartingElo, "after": state.PlayerB.CurrentElo},
		},
	})

	var winner any
	if state.WinnerPlayerID != nil {
		winner = *state.WinnerPlayerID
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO battles (id, player_a, player_b, winner, completed_at, meta)
		VALUES ($1, $2, $3, $4, now(), $5::jsonb)
		ON CONFLICT (id) DO NOTHING
	`, state.BattleID, state.PlayerA.PlayerID, state.PlayerB.PlayerID, winner, string(meta))
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}
