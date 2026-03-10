package middleware

import (
	"context"
	"errors"
	"net/http"

	"cs-term-fighter/backend/internal/session"
)

type SessionStore interface {
	Get(ctx context.Context, token string) (*session.UserSession, error)
}

type AuthenticatedUser struct {
	UserID    string `json:"userId"`
	Username  string `json:"username"`
	Email     string `json:"email,omitempty"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}

type authUserContextKey struct{}

func AttachSessionUser(store SessionStore, next http.Handler) http.Handler {
	if store == nil {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(session.CookieName)
		if err != nil || cookie == nil || cookie.Value == "" {
			next.ServeHTTP(w, r)
			return
		}

		sessionValue, err := store.Get(r.Context(), cookie.Value)
		if err != nil {
			http.Error(w, "failed to validate session", http.StatusInternalServerError)
			return
		}
		if sessionValue == nil {
			next.ServeHTTP(w, r)
			return
		}

		user := AuthenticatedUser{
			UserID:    sessionValue.UserID,
			Username:  sessionValue.Username,
			Email:     sessionValue.Email,
			AvatarURL: sessionValue.AvatarURL,
		}
		ctx := context.WithValue(r.Context(), authUserContextKey{}, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func CurrentAuthenticatedUser(r *http.Request) (AuthenticatedUser, bool) {
	value := r.Context().Value(authUserContextKey{})
	user, ok := value.(AuthenticatedUser)
	if !ok || user.UserID == "" {
		return AuthenticatedUser{}, false
	}
	return user, true
}

func RequireAuthenticatedUser(r *http.Request) (AuthenticatedUser, error) {
	user, ok := CurrentAuthenticatedUser(r)
	if !ok {
		return AuthenticatedUser{}, errors.New("authentication required")
	}
	return user, nil
}
