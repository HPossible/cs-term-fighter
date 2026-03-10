package pgstore

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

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