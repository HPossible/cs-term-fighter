package pgstore

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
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

	username := buildOAuthUsername(externalAuthID, name, email)
	var profile AuthUserProfile
	err := r.db.QueryRow(ctx, `
		INSERT INTO users (
			username,
			email,
			avatar_url,
			external_auth_id,
			last_seen_at
		)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (external_auth_id) DO UPDATE
		SET
			email = EXCLUDED.email,
			avatar_url = EXCLUDED.avatar_url,
			last_seen_at = now()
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

func nullableTrimmed(value string) any {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return trimmed
}

func (r *UserRepo) EnsureStarterRoster(ctx context.Context, userID string, rosterSize int) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return fmt.Errorf("user id is required")
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO owned_terms (
			user_id,
			term_definition_id,
			level,
			xp,
			current_hp,
			max_hp,
			power
		)
		SELECT
			$1::uuid,
			td.id,
			4,
			0,
			GREATEST(COALESCE((td.base_stats->>'hp')::int, 100), 1),
			GREATEST(COALESCE((td.base_stats->>'hp')::int, 100), 1),
			GREATEST(COALESCE((td.base_stats->>'power')::int, 40), 1)
		FROM term_definitions td
		ORDER BY random()
		LIMIT 1
		ON CONFLICT (user_id, term_definition_id) DO NOTHING
	`, userID)
	return err
}

func (r *UserRepo) GrantOwnedTermByKey(ctx context.Context, userID string, termKey string) error {
        userID = strings.TrimSpace(userID)
        termKey = strings.TrimSpace(strings.ToLower(termKey))
        if userID == "" {
                return fmt.Errorf("user id is required")
        }
        if termKey == "" {
                return fmt.Errorf("term key is required")
        }

        _, err := r.db.Exec(ctx, `
                INSERT INTO owned_terms (
                        user_id,
                        term_definition_id,
                        level,
                        xp,
                        current_hp,
                        max_hp,
                        power
                )
                SELECT
                        $1::uuid,
                        td.id,
                        4,
                        0,
                        GREATEST(COALESCE((td.base_stats->>'hp')::int, 100), 1),
                        GREATEST(COALESCE((td.base_stats->>'hp')::int, 100), 1),
                        GREATEST(COALESCE((td.base_stats->>'power')::int, 40), 1)
                FROM term_definitions td
                WHERE td.term_key = $2
                ON CONFLICT (user_id, term_definition_id) DO NOTHING
        `, userID, termKey)
        return err
}