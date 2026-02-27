package middleware

import (
	"errors"
	"net/http"
)

const DevUserHeader = "X-User-Id"

func RequireMatchingUserID(r *http.Request, playerID string) error {
	if playerID == "" {
		return errors.New("playerId is required")
	}
	userID := r.Header.Get(DevUserHeader)
	if userID == "" {
		return errors.New("X-User-Id header is required")
	}
	if userID != playerID {
		return errors.New("X-User-Id does not match playerId")
	}
	return nil
}
