package pgstore

import (
	"context"
	"net/http"

	"cs-term-fighter/backend/internal/battle"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TermRepo struct {
	db *pgxpool.Pool
}

func NewTermRepo(db *pgxpool.Pool) *TermRepo {
	return &TermRepo{db: db}
}

func (r *TermRepo) LoadBattleSide(ctx context.Context, userID string, limit int) (battle.BattleSideState, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			u.username,
			u.elo,
			ot.id::text AS owned_id,
			td.name,
			ot.level,
			GREATEST(ot.current_hp, 0) AS hp,
			GREATEST(ot.max_hp, 1) AS max_hp,
			GREATEST(ot.power, 1) AS power,
			td.moves
		FROM users u
		JOIN owned_terms ot ON ot.user_id = u.id
		JOIN term_definitions td ON td.id = ot.term_definition_id
		WHERE u.id = $1
		ORDER BY ot.created_at ASC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return battle.BattleSideState{}, err
	}
	defer rows.Close()

	side := battle.BattleSideState{
		PlayerID:        userID,
		Terms:           make([]battle.BattleTermState, 0, limit),
		ActiveTermIndex: 0,
	}

	for rows.Next() {
		var username string
		var elo int
		var ownedID string
		var name string
		var level int
		var hp int
		var maxHP int
		var power int
		var movesRaw []byte

		if err := rows.Scan(&username, &elo, &ownedID, &name, &level, &hp, &maxHP, &power, &movesRaw); err != nil {
			return battle.BattleSideState{}, err
		}

		side.Username = username
		side.StartingElo = elo
		side.CurrentElo = elo
		side.Terms = append(side.Terms, battle.BattleTermState{
			OwnedTermID: ownedID,
			Name:        name,
			Level:       level,
			HP:          hp,
			MaxHP:       maxHP,
			Power:       power,
			Fainted:     hp <= 0,
			Moves:       battle.DecodeMoves(movesRaw),
		})
	}
	if err := rows.Err(); err != nil {
		return battle.BattleSideState{}, err
	}

	if side.Username == "" {
		return battle.BattleSideState{}, battle.NewError(http.StatusNotFound, "user not found")
	}
	firstAlive := side.FirstAvailableTermIndex()
	if firstAlive == -1 {
		return battle.BattleSideState{}, battle.NewError(http.StatusUnprocessableEntity, "player has no usable terms")
	}
	side.ActiveTermIndex = firstAlive
	return side, nil
}
