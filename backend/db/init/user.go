package dbinit

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func GetUserProfile(ctx context.Context, db *pgxpool.Pool, userID string) (username, email, avatarURL string, err error) {
	err = db.QueryRow(ctx, `
		SELECT username, COALESCE(email, ''), COALESCE(avatar_url, '')
		FROM users
		WHERE id = $1::uuid
	`, userID).Scan(&username, &email, &avatarURL)
	return
}

func InsertUser(ctx context.Context, db *pgxpool.Pool, displayName, email, externalAuthID, profileImageURL string) (string, error) {
	if email == "" && externalAuthID == "" {
		return "", fmt.Errorf("email or external auth id is required")
	}
	if displayName == "" {
		if email != "" {
			displayName = strings.Split(email, "@")[0]
		} else {
			displayName = "player"
		}
	}

	var userID string
	err := db.QueryRow(ctx, `
		SELECT id::text
		FROM users
		WHERE ($1 <> '' AND email = $1)
		   OR ($2 <> '' AND external_auth_id = $2)
		LIMIT 1
	`, email, externalAuthID).Scan(&userID)
	if err != nil {
		if err != pgx.ErrNoRows {
			return "", err
		}

		err = db.QueryRow(ctx, `
			INSERT INTO users (username, email, external_auth_id, avatar_url)
			VALUES ($1, $2, $3, $4)
			RETURNING id::text
		`, displayName, email, externalAuthID, profileImageURL).Scan(&userID)
		if err != nil {
			return "", err
		}
		return userID, nil
	}

	_, err = db.Exec(ctx, `
		UPDATE users
		SET username = $2,
		    avatar_url = $3,
		    external_auth_id = CASE WHEN $4 <> '' THEN $4 ELSE external_auth_id END,
		    email = CASE WHEN $5 <> '' THEN $5 ELSE email END
		WHERE id = $1::uuid
	`, userID, displayName, profileImageURL, externalAuthID, email)
	if err != nil {
		return "", err
	}

	return userID, nil
}

func AddSessionID(ctx context.Context, db *pgxpool.Pool, userID, sessionID string, ttl time.Duration) error {
	expiresAt := time.Now().Add(ttl)
	_, err := db.Exec(ctx, `
		INSERT INTO user_sessions (session_id, user_id, expires_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (session_id)
		DO UPDATE SET user_id = EXCLUDED.user_id, expires_at = EXCLUDED.expires_at
	`, sessionID, userID, expiresAt)
	return err
}

func ValidateSessionID(ctx context.Context, db *pgxpool.Pool, sessionID string) (string, bool, error) {
	var userID string
	err := db.QueryRow(ctx, `
		SELECT user_id::text
		FROM user_sessions
		WHERE session_id = $1 AND expires_at > now()
	`, sessionID).Scan(&userID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", false, nil
		}
		return "", false, err
	}
	return userID, true, nil
}
