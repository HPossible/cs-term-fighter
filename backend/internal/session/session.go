package session

import (
	"context"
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
