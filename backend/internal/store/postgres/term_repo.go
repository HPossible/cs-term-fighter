package pgstore

import (
	"context"
	"net/http"
	"strings"

	"cs-term-fighter/backend/internal/battle"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TermRepo struct {
	db *pgxpool.Pool
}

func NewTermRepo(db *pgxpool.Pool) *TermRepo {
	return &TermRepo{db: db}
}

func (r *TermRepo) LoadBattleSide(ctx context.Context, userID string, limit int, selectedTermIDs []string) (battle.BattleSideState, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return battle.BattleSideState{}, battle.NewError(http.StatusBadRequest, "user id is required")
	}
	if _, err := uuid.Parse(userID); err != nil {
		return battle.BattleSideState{}, battle.NewError(http.StatusBadRequest, "invalid user id")
	}

	if limit <= 0 {
		limit = 1
	}

	normalizedSelected := make([]string, 0, len(selectedTermIDs))
	seenSelected := make(map[string]struct{}, len(selectedTermIDs))
	for _, termID := range selectedTermIDs {
		termID = strings.TrimSpace(termID)
		if termID == "" {
			continue
		}
		if _, err := uuid.Parse(termID); err != nil {
			return battle.BattleSideState{}, battle.NewError(http.StatusBadRequest, "invalid selected term id")
		}
		if _, exists := seenSelected[termID]; exists {
			continue
		}
		seenSelected[termID] = struct{}{}
		normalizedSelected = append(normalizedSelected, termID)
	}

	var rows pgx.Rows
	var err error
	if len(normalizedSelected) > 0 {
		rows, err = r.db.Query(ctx, `
			SELECT
				u.username,
				u.elo,
				ot.id::text AS owned_id,
				td.name,
				COALESCE(ot.nickname, ''),
				COALESCE(td.term_key, ''),
				COALESCE(td.rarity, ''),
				COALESCE(to_jsonb(td)->>'image_url', ''),
				ot.level,
				ot.xp,
				GREATEST(ot.current_hp, 0) AS hp,
				GREATEST(ot.max_hp, 1) AS max_hp,
				GREATEST(ot.power, 1) AS power,
				td.moves
			FROM users u
			JOIN owned_terms ot ON ot.user_id = u.id
			JOIN term_definitions td ON td.id = ot.term_definition_id
			WHERE u.id = $1
			  AND ot.id::text = ANY($2::text[])
			ORDER BY array_position($2::text[], ot.id::text), ot.created_at ASC
			LIMIT $3
		`, userID, normalizedSelected, limit)
	} else {
		rows, err = r.db.Query(ctx, `
			SELECT
				u.username,
				u.elo,
				ot.id::text AS owned_id,
				td.name,
				COALESCE(ot.nickname, ''),
				COALESCE(td.term_key, ''),
				COALESCE(td.rarity, ''),
				COALESCE(to_jsonb(td)->>'image_url', ''),
				ot.level,
				ot.xp,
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
	}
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
		var nickname string
		var termKey string
		var rarity string
		var imageURL string
		var level int
		var xp int
		var hp int
		var maxHP int
		var power int
		var movesRaw []byte

		if err := rows.Scan(
			&username,
			&elo,
			&ownedID,
			&name,
			&nickname,
			&termKey,
			&rarity,
			&imageURL,
			&level,
			&xp,
			&hp,
			&maxHP,
			&power,
			&movesRaw,
		); err != nil {
			return battle.BattleSideState{}, err
		}

		level = battle.ClampLevel(level)
		xp = battle.ClampXP(xp)
		stats := battle.GenerateTermStatsForTerm(termKey, level)
		moves := battle.ScaleMovesForLevel(termKey, level, battle.DecodeMoves(movesRaw))
		hp = stats.MaxHP
		_ = maxHP
		_ = power

		side.Username = username
		side.StartingElo = elo
		side.CurrentElo = elo
		side.Terms = append(side.Terms, battle.BattleTermState{
			OwnedTermID: ownedID,
			Name:        name,
			Nickname:    nickname,
			TermKey:     termKey,
			Rarity:      rarity,
			ImageURL:    imageURL,
			Level:       level,
			XP:          xp,
			HP:          hp,
			MaxHP:       stats.MaxHP,
			Power:       stats.Power,
			Fainted:     false,
			Moves:       moves,
		})
	}
	if err := rows.Err(); err != nil {
		return battle.BattleSideState{}, err
	}

	if side.Username == "" {
		var userExists bool
		if err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1::uuid)`, userID).Scan(&userExists); err != nil {
			return battle.BattleSideState{}, err
		}
		if userExists {
			if len(normalizedSelected) > 0 {
				return battle.BattleSideState{}, battle.NewError(http.StatusUnprocessableEntity, "selected terms are invalid for this roster")
			}
			return battle.BattleSideState{}, battle.NewError(http.StatusUnprocessableEntity, "player has no usable terms")
		}
		return battle.BattleSideState{}, battle.NewError(http.StatusNotFound, "user not found")
	}
	firstAlive := side.FirstAvailableTermIndex()
	if firstAlive == -1 {
		return battle.BattleSideState{}, battle.NewError(http.StatusUnprocessableEntity, "player has no usable terms")
	}
	side.ActiveTermIndex = firstAlive
	return side, nil
}

func (r *TermRepo) ListBattleReadyUsers(ctx context.Context, minTerms int, limit int) ([]battle.BattleReadyUser, error) {
	if minTerms <= 0 {
		minTerms = 1
	}
	if limit <= 0 {
		limit = 32
	}

	rows, err := r.db.Query(ctx, `
		SELECT
			u.id::text,
			u.username,
			u.elo,
			COALESCE(u.avatar_url, ''),
			COUNT(ot.id) AS term_count
		FROM users u
		LEFT JOIN owned_terms ot ON ot.user_id = u.id
		GROUP BY u.id, u.username, u.elo, u.avatar_url
		HAVING COUNT(ot.id) >= $1
		ORDER BY u.created_at ASC
		LIMIT $2
	`, minTerms, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]battle.BattleReadyUser, 0, limit)
	for rows.Next() {
		var user battle.BattleReadyUser
		if err := rows.Scan(&user.UserID, &user.Username, &user.Elo, &user.AvatarURL, &user.TermCount); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return users, nil
}

func (r *TermRepo) ListOwnedTerms(ctx context.Context, userID string) ([]battle.BattleTermState, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, battle.NewError(http.StatusBadRequest, "user id is required")
	}
	if _, err := uuid.Parse(userID); err != nil {
		return nil, battle.NewError(http.StatusBadRequest, "invalid user id")
	}

	rows, err := r.db.Query(ctx, `
		SELECT
			ot.id::text AS owned_id,
			td.name,
			COALESCE(ot.nickname, ''),
			COALESCE(td.term_key, ''),
			COALESCE(td.rarity, ''),
			COALESCE(to_jsonb(td)->>'image_url', ''),
			ot.level,
			ot.xp,
			GREATEST(ot.current_hp, 0) AS hp,
			GREATEST(ot.max_hp, 1) AS max_hp,
			GREATEST(ot.power, 1) AS power,
			td.moves
		FROM owned_terms ot
		JOIN term_definitions td ON td.id = ot.term_definition_id
		WHERE ot.user_id = $1
		ORDER BY ot.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	terms := make([]battle.BattleTermState, 0)
	for rows.Next() {
		var ownedID string
		var name string
		var nickname string
		var termKey string
		var rarity string
		var imageURL string
		var level int
		var xp int
		var hp int
		var maxHP int
		var power int
		var movesRaw []byte

		if err := rows.Scan(
			&ownedID,
			&name,
			&nickname,
			&termKey,
			&rarity,
			&imageURL,
			&level,
			&xp,
			&hp,
			&maxHP,
			&power,
			&movesRaw,
		); err != nil {
			return nil, err
		}

		level = battle.ClampLevel(level)
		xp = battle.ClampXP(xp)
		stats := battle.GenerateTermStatsForTerm(termKey, level)
		hp = stats.MaxHP
		_ = maxHP
		_ = power

		terms = append(terms, battle.BattleTermState{
			OwnedTermID: ownedID,
			Name:        name,
			Nickname:    nickname,
			TermKey:     termKey,
			Rarity:      rarity,
			ImageURL:    imageURL,
			Level:       level,
			XP:          xp,
			HP:          hp,
			MaxHP:       stats.MaxHP,
			Power:       stats.Power,
			Fainted:     false,
			Moves:       battle.ScaleMovesForLevel(termKey, level, battle.DecodeMoves(movesRaw)),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return terms, nil
}

func (r *TermRepo) ListWildCatalogTerms(ctx context.Context) ([]battle.WildCatalogTerm, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			COALESCE(term_key, ''),
			COALESCE(name, ''),
			COALESCE(rarity, '')
		FROM term_definitions
		ORDER BY LOWER(COALESCE(name, term_key)), COALESCE(name, term_key), term_key
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	terms := make([]battle.WildCatalogTerm, 0, 32)
	for rows.Next() {
		var termKey string
		var name string
		var rarity string
		if err := rows.Scan(&termKey, &name, &rarity); err != nil {
			return nil, err
		}

		termKey = strings.TrimSpace(termKey)
		name = strings.TrimSpace(name)
		if termKey == "" && name == "" {
			continue
		}
		if name == "" {
			name = termKey
		}

		terms = append(terms, battle.WildCatalogTerm{
			TermKey: termKey,
			Name:    name,
			Rarity:  strings.TrimSpace(rarity),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return terms, nil
}
