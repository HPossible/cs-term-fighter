package session

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"
)

const CookieName = "session_token"

type UserSession struct {
	UserID    string `json:"userId"`
	Username  string `json:"username"`
	Email     string `json:"email,omitempty"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}

type Store interface {
	Save(ctx context.Context, token string, value UserSession, ttl time.Duration) error
	Get(ctx context.Context, token string) (*UserSession, error)
	Delete(ctx context.Context, token string) error
}

func CookieSecureFromEnv() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("COOKIE_SECURE")), "true")
}

func CookieSameSiteFromEnv() http.SameSite {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("COOKIE_SAMESITE"))) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	case "lax", "":
		return http.SameSiteLaxMode
	default:
		return http.SameSiteLaxMode
	}
}
