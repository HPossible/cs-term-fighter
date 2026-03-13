package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"cs-term-fighter/backend/internal/battle"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepo struct {
	db *pgxpool.Pool
}

func NewUserRepo(db *pgxpool.Pool) *UserRepo {
	return &UserRepo{db: db}
}

type AuthUserProfile struct {
	UserID    string
	Username  string
	Email     string
	AvatarURL string
}

type authUserRecord struct {
	AuthUserProfile
	ExternalAuthID string
}

func (r *UserRepo) UpdateEloTx(ctx context.Context, tx pgx.Tx, userID string, elo int) error {
	_, err := tx.Exec(ctx, `UPDATE users SET elo = $1 WHERE id = $2`, elo, userID)
	return err
}

func (r *UserRepo) UpsertGoogleUser(
	ctx context.Context,
	externalAuthID string,
	email string,
	name string,
	avatarURL string,
) (AuthUserProfile, error) {
	externalAuthID = strings.TrimSpace(externalAuthID)
	if externalAuthID == "" {
		return AuthUserProfile{}, fmt.Errorf("external auth id is required")
	}

	email = strings.TrimSpace(email)
	avatarURL = strings.TrimSpace(avatarURL)

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return AuthUserProfile{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if existing, found, err := findAuthUserByExternalAuthIDTx(ctx, tx, externalAuthID); err != nil {
		return AuthUserProfile{}, err
	} else if found {
		profile, err := updateAuthUserTx(ctx, tx, existing.UserID, externalAuthID, email, avatarURL)
		if err != nil {
			return AuthUserProfile{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return AuthUserProfile{}, err
		}
		return profile, nil
	}

	if email != "" {
		if existing, found, err := findAuthUserByEmailTx(ctx, tx, email); err != nil {
			return AuthUserProfile{}, err
		} else if found {
			if existing.ExternalAuthID != "" && existing.ExternalAuthID != externalAuthID {
				return AuthUserProfile{}, fmt.Errorf("email %q is already linked to another account", email)
			}
			profile, err := updateAuthUserTx(ctx, tx, existing.UserID, externalAuthID, email, avatarURL)
			if err != nil {
				return AuthUserProfile{}, err
			}
			if err := tx.Commit(ctx); err != nil {
				return AuthUserProfile{}, err
			}
			return profile, nil
		}
	}

	baseUsername := buildOAuthUsername(externalAuthID, name, email)
	for attempt := 0; attempt < 10; attempt++ {
		profile, err := insertAuthUserTx(ctx, tx, oauthUsernameCandidate(baseUsername, attempt), externalAuthID, email, avatarURL)
		if err == nil {
			if err := tx.Commit(ctx); err != nil {
				return AuthUserProfile{}, err
			}
			return profile, nil
		}

		switch {
		case isUniqueViolation(err, "users_username_key"):
			continue
		case isUniqueViolation(err, "users_external_auth_id_key"):
			existing, found, lookupErr := findAuthUserByExternalAuthIDTx(ctx, tx, externalAuthID)
			if lookupErr != nil {
				return AuthUserProfile{}, lookupErr
			}
			if !found {
				return AuthUserProfile{}, err
			}
			profile, updateErr := updateAuthUserTx(ctx, tx, existing.UserID, externalAuthID, email, avatarURL)
			if updateErr != nil {
				return AuthUserProfile{}, updateErr
			}
			if err := tx.Commit(ctx); err != nil {
				return AuthUserProfile{}, err
			}
			return profile, nil
		case email != "" && isUniqueViolation(err, "users_email_key"):
			existing, found, lookupErr := findAuthUserByEmailTx(ctx, tx, email)
			if lookupErr != nil {
				return AuthUserProfile{}, lookupErr
			}
			if !found {
				return AuthUserProfile{}, err
			}
			if existing.ExternalAuthID != "" && existing.ExternalAuthID != externalAuthID {
				return AuthUserProfile{}, fmt.Errorf("email %q is already linked to another account", email)
			}
			profile, updateErr := updateAuthUserTx(ctx, tx, existing.UserID, externalAuthID, email, avatarURL)
			if updateErr != nil {
				return AuthUserProfile{}, updateErr
			}
			if err := tx.Commit(ctx); err != nil {
				return AuthUserProfile{}, err
			}
			return profile, nil
		default:
			return AuthUserProfile{}, err
		}
	}

	return AuthUserProfile{}, fmt.Errorf("unable to allocate unique username for oauth user")
}

func buildOAuthUsername(externalAuthID string, name string, email string) string {
	base := normalizeUsernameSeed(name)
	if base == "" {
		base = normalizeUsernameSeed(email)
	}
	if base == "" {
		base = "trainer"
	}

	suffix := normalizeUsernameSeed(externalAuthID)
	if len(suffix) > 10 {
		suffix = suffix[len(suffix)-10:]
	}
	if suffix == "" {
		return base
	}

	return fmt.Sprintf("%s_%s", base, suffix)
}

func normalizeUsernameSeed(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return ""
	}

	var out []rune
	lastUnderscore := false
	for _, r := range value {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			out = append(out, r)
			lastUnderscore = false
		case r == ' ' || r == '-' || r == '_' || r == '.':
			if !lastUnderscore {
				out = append(out, '_')
				lastUnderscore = true
			}
		}
	}
	clean := strings.Trim(string(out), "_")
	if clean == "" {
		return ""
	}
	if len(clean) > 30 {
		return clean[:30]
	}
	return clean
}

func oauthUsernameCandidate(base string, attempt int) string {
	if attempt <= 0 {
		return base
	}
	return fmt.Sprintf("%s_%d", base, attempt+1)
}

func nullableTrimmed(value string) any {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return trimmed
}

func findAuthUserByExternalAuthIDTx(ctx context.Context, tx pgx.Tx, externalAuthID string) (authUserRecord, bool, error) {
	return findAuthUserTx(ctx, tx, "external_auth_id = $1", externalAuthID)
}

func findAuthUserByEmailTx(ctx context.Context, tx pgx.Tx, email string) (authUserRecord, bool, error) {
	return findAuthUserTx(ctx, tx, "email = $1", email)
}

func findAuthUserTx(ctx context.Context, tx pgx.Tx, predicate string, value string) (authUserRecord, bool, error) {
	var user authUserRecord
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			id::text,
			username,
			COALESCE(email, ''),
			COALESCE(avatar_url, ''),
			COALESCE(external_auth_id, '')
		FROM users
		WHERE %s
		FOR UPDATE
	`, predicate), value).Scan(
		&user.UserID,
		&user.Username,
		&user.Email,
		&user.AvatarURL,
		&user.ExternalAuthID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return authUserRecord{}, false, nil
	}
	if err != nil {
		return authUserRecord{}, false, err
	}
	return user, true, nil
}

func updateAuthUserTx(ctx context.Context, tx pgx.Tx, userID, externalAuthID, email, avatarURL string) (AuthUserProfile, error) {
	var profile AuthUserProfile
	err := tx.QueryRow(ctx, `
		UPDATE users
		SET
			email = $2,
			avatar_url = $3,
			external_auth_id = COALESCE(external_auth_id, $1),
			last_seen_at = now()
		WHERE id = $4::uuid
		RETURNING id::text, username, COALESCE(email, ''), COALESCE(avatar_url, '')
	`, externalAuthID, nullableTrimmed(email), nullableTrimmed(avatarURL), userID).Scan(
		&profile.UserID,
		&profile.Username,
		&profile.Email,
		&profile.AvatarURL,
	)
	if err != nil {
		return AuthUserProfile{}, err
	}
	return profile, nil
}

func insertAuthUserTx(ctx context.Context, tx pgx.Tx, username, externalAuthID, email, avatarURL string) (AuthUserProfile, error) {
	var profile AuthUserProfile
	err := tx.QueryRow(ctx, `
		INSERT INTO users (
			username,
			email,
			avatar_url,
			external_auth_id,
			last_seen_at
		)
		VALUES ($1, $2, $3, $4, now())
		RETURNING id::text, username, COALESCE(email, ''), COALESCE(avatar_url, '')
	`, username, nullableTrimmed(email), nullableTrimmed(avatarURL), externalAuthID).Scan(
		&profile.UserID,
		&profile.Username,
		&profile.Email,
		&profile.AvatarURL,
	)
	if err != nil {
		return AuthUserProfile{}, err
	}
	return profile, nil
}

func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	if pgErr.Code != "23505" {
		return false
	}
	return constraint == "" || pgErr.ConstraintName == constraint
}

func (r *UserRepo) EnsureStarterRoster(ctx context.Context, userID string, rosterSize int) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return fmt.Errorf("user id is required")
	}
	if _, err := uuid.Parse(userID); err != nil {
		return fmt.Errorf("invalid user id")
	}

	if rosterSize <= 0 {
		rosterSize = 3
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var lockedUserID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM users WHERE id = $1::uuid FOR UPDATE`, userID).Scan(&lockedUserID); err != nil {
		return err
	}

	var existingCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM owned_terms WHERE user_id = $1::uuid`, userID).Scan(&existingCount); err != nil {
		return err
	}
	if existingCount >= rosterSize {
		return tx.Commit(ctx)
	}

	needed := rosterSize - existingCount
	if needed <= 0 {
		return tx.Commit(ctx)
	}

	type starterTermSeed struct {
		definitionID string
		termKey      string
		termName     string
	}
	seeds := make([]starterTermSeed, 0, needed)
	rows, err := tx.Query(ctx, `
		SELECT
			td.id::text,
			COALESCE(td.term_key, ''),
			COALESCE(td.name, '')
		FROM term_definitions td
		WHERE UPPER(COALESCE(td.rarity, '')) IN ('COMMON', 'RARE')
		  AND NOT EXISTS (
			SELECT 1
			FROM owned_terms ot
			WHERE ot.user_id = $1::uuid
			  AND ot.term_definition_id = td.id
		  )
		ORDER BY random()
		LIMIT $2
	`, userID, needed)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var seed starterTermSeed
		if err := rows.Scan(&seed.definitionID, &seed.termKey, &seed.termName); err != nil {
			return err
		}
		seeds = append(seeds, seed)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	if len(seeds) < needed {
		return fmt.Errorf("insufficient common/rare term definitions to provision starter roster")
	}

	for _, seed := range seeds {
		termKey := strings.TrimSpace(seed.termKey)
		if termKey == "" {
			termKey = seed.termName
		}
		stats := battle.GenerateTermStatsForTerm(termKey, battle.MinTermLevel)
		if _, err := tx.Exec(ctx, `
			INSERT INTO owned_terms (
				id,
				user_id,
				term_definition_id,
				level,
				xp,
				current_hp,
				max_hp,
				power
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 0, $5, $5, $6)
			ON CONFLICT (user_id, term_definition_id) DO NOTHING
		`, uuid.NewString(), userID, seed.definitionID, battle.MinTermLevel, stats.MaxHP, stats.Power); err != nil {
			return err
		}
	}

	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM owned_terms WHERE user_id = $1::uuid`, userID).Scan(&existingCount); err != nil {
		return err
	}
	if existingCount < rosterSize {
		return fmt.Errorf("failed to provision full starter roster")
	}

	return tx.Commit(ctx)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (r *UserRepo) BackfillOwnedTermsLevelOne(ctx context.Context) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS app_migrations (
			name TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`); err != nil {
		return err
	}

	const migrationName = "owned_terms_reset_level_1_v1"
	var alreadyApplied bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_migrations WHERE name = $1)`, migrationName).Scan(&alreadyApplied); err != nil {
		return err
	}
	if alreadyApplied {
		return tx.Commit(ctx)
	}

	rows, err := tx.Query(ctx, `
		SELECT ot.id::text, COALESCE(td.term_key, ''), COALESCE(td.name, '')
		FROM owned_terms ot
		JOIN term_definitions td ON td.id = ot.term_definition_id
		FOR UPDATE
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type ownedTermSeed struct {
		id      string
		termKey string
	}
	ownedTermIDs := make([]ownedTermSeed, 0, 64)
	for rows.Next() {
		var termID string
		var termKey string
		var termName string
		if err := rows.Scan(&termID, &termKey, &termName); err != nil {
			return err
		}
		if strings.TrimSpace(termKey) == "" {
			termKey = termName
		}
		ownedTermIDs = append(ownedTermIDs, ownedTermSeed{id: termID, termKey: termKey})
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, term := range ownedTermIDs {
		stats := battle.GenerateTermStatsForTerm(term.termKey, battle.MinTermLevel)
		if _, err := tx.Exec(ctx, `
			UPDATE owned_terms
			SET level = $1, xp = 0, current_hp = $2, max_hp = $2, power = $3
			WHERE id = $4::uuid
		`, battle.MinTermLevel, stats.MaxHP, stats.Power, term.id); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `INSERT INTO app_migrations(name) VALUES ($1) ON CONFLICT (name) DO NOTHING`, migrationName); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *UserRepo) BackfillRenameGolangTermToClaude(ctx context.Context) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS app_migrations (
			name TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`); err != nil {
		return err
	}

	const migrationName = "rename_term_golang_to_claude_v1"
	var alreadyApplied bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_migrations WHERE name = $1)`, migrationName).Scan(&alreadyApplied); err != nil {
		return err
	}
	if alreadyApplied {
		return tx.Commit(ctx)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE term_definitions
		SET term_key = 'claude',
		    name = 'Claude'
		WHERE term_key = 'golang'
	`); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `INSERT INTO app_migrations(name) VALUES ($1) ON CONFLICT (name) DO NOTHING`, migrationName); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *UserRepo) BackfillRenameRedisAndRecursionTerms(ctx context.Context) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS app_migrations (
			name TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`); err != nil {
		return err
	}

	const migrationName = "rename_terms_redis_to_recursion_and_recursion_to_gemini_v1"
	var alreadyApplied bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_migrations WHERE name = $1)`, migrationName).Scan(&alreadyApplied); err != nil {
		return err
	}
	if alreadyApplied {
		return tx.Commit(ctx)
	}

	const tempKey = "__tmp_recursion_to_gemini_v1__"

	if _, err := tx.Exec(ctx, `
		UPDATE term_definitions
		SET term_key = $1, name = $1
		WHERE term_key = 'recursion'
		  AND EXISTS (SELECT 1 FROM term_definitions WHERE term_key = 'redis')
		  AND NOT EXISTS (SELECT 1 FROM term_definitions WHERE term_key = 'gemini')
	`, tempKey); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE term_definitions
		SET term_key = 'recursion',
		    name = 'Recursion'
		WHERE term_key = 'redis'
		  AND NOT EXISTS (SELECT 1 FROM term_definitions WHERE term_key = 'recursion')
	`); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE term_definitions
		SET term_key = 'gemini',
		    name = 'Gemini'
		WHERE term_key = $1
	`, tempKey); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE term_definitions
		SET name = 'Recursion'
		WHERE term_key = 'recursion'
	`); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE term_definitions
		SET name = 'Gemini'
		WHERE term_key = 'gemini'
	`); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `INSERT INTO app_migrations(name) VALUES ($1) ON CONFLICT (name) DO NOTHING`, migrationName); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *UserRepo) SyncRosterCatalogDefinitions(ctx context.Context) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS app_migrations (
			name TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`); err != nil {
		return err
	}

	const migrationName = "sync_term_definitions_roster_v2"
	var alreadyApplied bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_migrations WHERE name = $1)`, migrationName).Scan(&alreadyApplied); err != nil {
		return err
	}
	if alreadyApplied {
		return tx.Commit(ctx)
	}

	for _, term := range battle.CatalogTerms() {
		if len(term.Moves) == 0 {
			continue
		}
		totalDamage := 0
		for _, move := range term.Moves {
			totalDamage += move.Damage
		}
		basePower := 0
		if len(term.Moves) > 0 {
			basePower = totalDamage / len(term.Moves)
		}

		baseStatsJSON, err := json.Marshal(map[string]any{
			"hp":    term.BaseHP,
			"power": basePower,
			"role":  term.Role,
		})
		if err != nil {
			return err
		}
		movesJSON, err := json.Marshal(term.Moves)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO term_definitions (term_key, name, rarity, base_stats, moves)
			VALUES ($1, $2, $3, $4::jsonb, $5::jsonb)
			ON CONFLICT (term_key) DO UPDATE SET
				name = EXCLUDED.name,
				rarity = EXCLUDED.rarity,
				base_stats = EXCLUDED.base_stats,
				moves = EXCLUDED.moves
		`, term.TermKey, term.Name, term.Rarity, baseStatsJSON, movesJSON); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `INSERT INTO app_migrations(name) VALUES ($1) ON CONFLICT (name) DO NOTHING`, migrationName); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *UserRepo) BackfillOwnedTermsCatalogStats(ctx context.Context) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS app_migrations (
			name TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`); err != nil {
		return err
	}

	const migrationName = "owned_terms_catalog_stats_v2"
	var alreadyApplied bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_migrations WHERE name = $1)`, migrationName).Scan(&alreadyApplied); err != nil {
		return err
	}
	if alreadyApplied {
		return tx.Commit(ctx)
	}

	rows, err := tx.Query(ctx, `
		SELECT
			ot.id::text,
			ot.level,
			ot.current_hp,
			COALESCE(td.term_key, ''),
			COALESCE(td.name, '')
		FROM owned_terms ot
		JOIN term_definitions td ON td.id = ot.term_definition_id
		FOR UPDATE
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type ownedTermRecord struct {
		ID        string
		Level     int
		CurrentHP int
		TermKey   string
		TermName  string
	}
	records := make([]ownedTermRecord, 0, 128)
	for rows.Next() {
		var rec ownedTermRecord
		if err := rows.Scan(&rec.ID, &rec.Level, &rec.CurrentHP, &rec.TermKey, &rec.TermName); err != nil {
			return err
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, rec := range records {
		termKey := strings.TrimSpace(rec.TermKey)
		if termKey == "" {
			termKey = rec.TermName
		}
		stats := battle.GenerateTermStatsForTerm(termKey, battle.ClampLevel(rec.Level))
		currentHP := rec.CurrentHP
		if currentHP <= 0 {
			currentHP = 0
		} else {
			currentHP = min(currentHP, stats.MaxHP)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE owned_terms
			SET current_hp = $1, max_hp = $2, power = $3
			WHERE id = $4::uuid
		`, currentHP, stats.MaxHP, stats.Power, rec.ID); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `INSERT INTO app_migrations(name) VALUES ($1) ON CONFLICT (name) DO NOTHING`, migrationName); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *UserRepo) BackfillOwnedTermsXPToCumulativeModel(ctx context.Context) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS app_migrations (
			name TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`); err != nil {
		return err
	}

	const migrationName = "owned_terms_xp_to_cumulative_v1"
	var alreadyApplied bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_migrations WHERE name = $1)`, migrationName).Scan(&alreadyApplied); err != nil {
		return err
	}
	if alreadyApplied {
		return tx.Commit(ctx)
	}

	// Normalize legacy XP to the cumulative-threshold model while preserving level.
	// Thresholds: L1=0, L2=10, L3=50, L4=140, L5=300.
	if _, err := tx.Exec(ctx, `
		UPDATE owned_terms
		SET
			level = CASE
				WHEN level < 1 THEN 1
				WHEN level > 5 THEN 5
				ELSE level
			END,
			xp = CASE
				WHEN level <= 1 THEN 0
				WHEN level = 2 THEN 10
				WHEN level = 3 THEN 50
				WHEN level = 4 THEN 140
				ELSE 300
			END
	`); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `INSERT INTO app_migrations(name) VALUES ($1) ON CONFLICT (name) DO NOTHING`, migrationName); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *UserRepo) ApplyWildBattleOutcome(ctx context.Context, outcome battle.WildBattleOutcome) error {
	winnerID := strings.TrimSpace(outcome.WinnerPlayerID)
	if winnerID == "" {
		return fmt.Errorf("winner player id is required")
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	participantSet := make(map[string]struct{}, len(outcome.ParticipantTermIDs))
	for _, termID := range outcome.ParticipantTermIDs {
		termID = strings.TrimSpace(termID)
		if termID == "" {
			continue
		}
		participantSet[termID] = struct{}{}
	}
	participantIDs := make([]string, 0, len(participantSet))
	for termID := range participantSet {
		participantIDs = append(participantIDs, termID)
	}

	if err := r.applyXPToOwnedTermsTx(ctx, tx, winnerID, participantIDs, outcome.BattleXP); err != nil {
		return err
	}

	captureKey := strings.TrimSpace(strings.ToLower(outcome.CaptureTermKey))
	if captureKey != "" {
		if err := r.captureOrMergeWildTermTx(ctx, tx, winnerID, captureKey, outcome.CaptureTermLevel, outcome.BattleXP); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *UserRepo) RestoreAllTermsToFullHP(ctx context.Context, userID string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return fmt.Errorf("user id is required")
	}
	if _, err := uuid.Parse(userID); err != nil {
		return fmt.Errorf("invalid user id")
	}
	_, err := r.db.Exec(ctx, `
		UPDATE owned_terms
		SET current_hp = max_hp
		WHERE user_id = $1::uuid
	`, userID)
	return err
}

func (r *UserRepo) applyXPToOwnedTermsTx(ctx context.Context, tx pgx.Tx, userID string, ownedTermIDs []string, xpGain int) error {
	if xpGain <= 0 || len(ownedTermIDs) == 0 {
		return nil
	}
	for _, ownedTermID := range ownedTermIDs {
		var xp int
		var termKey string
		var termName string
		err := tx.QueryRow(ctx, `
			SELECT ot.xp, COALESCE(td.term_key, ''), COALESCE(td.name, '')
			FROM owned_terms ot
			JOIN term_definitions td ON td.id = ot.term_definition_id
			WHERE ot.id = $1::uuid AND ot.user_id = $2::uuid
			FOR UPDATE
		`, ownedTermID, userID).Scan(&xp, &termKey, &termName)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(termKey) == "" {
			termKey = termName
		}

		nextXP, nextLevel := battle.ApplyXPGain(xp, xpGain)
		stats := battle.GenerateTermStatsForTerm(termKey, nextLevel)
		if _, err := tx.Exec(ctx, `
			UPDATE owned_terms
			SET xp = $1, level = $2, current_hp = $3, max_hp = $3, power = $4
			WHERE id = $5::uuid
		`, nextXP, nextLevel, stats.MaxHP, stats.Power, ownedTermID); err != nil {
			return err
		}
	}
	return nil
}

func (r *UserRepo) captureOrMergeWildTermTx(ctx context.Context, tx pgx.Tx, userID string, termKey string, _ int, mergeXPGain int) error {
	var termDefinitionID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM term_definitions WHERE term_key = $1`, termKey).Scan(&termDefinitionID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("missing term definition for term key %q", termKey)
		}
		return err
	}

	var existingOwnedTermID string
	var existingXP int
	err := tx.QueryRow(ctx, `
		SELECT id::text, xp
		FROM owned_terms
		WHERE user_id = $1::uuid AND term_definition_id = $2::uuid
		FOR UPDATE
	`, userID, termDefinitionID).Scan(&existingOwnedTermID, &existingXP)
	switch {
	case err == nil:
		if mergeXPGain <= 0 {
			return nil
		}
		nextXP, nextLevel := battle.ApplyXPGain(existingXP, mergeXPGain)
		stats := battle.GenerateTermStatsForTerm(termKey, nextLevel)
		_, err = tx.Exec(ctx, `
			UPDATE owned_terms
			SET xp = $1, level = $2, current_hp = $3, max_hp = $3, power = $4
			WHERE id = $5::uuid
		`, nextXP, nextLevel, stats.MaxHP, stats.Power, existingOwnedTermID)
		return err
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}

	ownedTermID := uuid.NewString()
	capturedLevel := 1
	stats := battle.GenerateTermStatsForTerm(termKey, capturedLevel)

	commandTag, err := tx.Exec(ctx, `
		INSERT INTO owned_terms (
			id,
			user_id,
			term_definition_id,
			level,
			xp,
			current_hp,
			max_hp,
			power
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 0, $5, $5, $6)
		ON CONFLICT (user_id, term_definition_id) DO NOTHING
	`, ownedTermID, userID, termDefinitionID, capturedLevel, stats.MaxHP, stats.Power)
	if err != nil {
		return err
	}
	if commandTag.RowsAffected() > 0 || mergeXPGain <= 0 {
		return nil
	}

	// Handle concurrent capture by applying merge XP to the term that won the race.
	return r.captureOrMergeWildTermTx(ctx, tx, userID, termKey, 1, mergeXPGain)
}
