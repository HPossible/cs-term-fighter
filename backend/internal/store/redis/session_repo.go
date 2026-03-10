package redisstore

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"cs-term-fighter/backend/internal/session"
	"github.com/redis/go-redis/v9"
)

type SessionRepo struct {
	client *redis.Client
}

func NewSessionRepo(client *redis.Client) *SessionRepo {
	return &SessionRepo{client: client}
}

func (r *SessionRepo) Save(ctx context.Context, token string, value session.UserSession, ttl time.Duration) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("session token is required")
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}

	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return r.client.Set(ctx, sessionKey(token), payload, ttl).Err()
}

func (r *SessionRepo) Get(ctx context.Context, token string) (*session.UserSession, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, nil
	}

	raw, err := r.client.Get(ctx, sessionKey(token)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, err
	}

	var value session.UserSession
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return &value, nil
}

func (r *SessionRepo) Delete(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	return r.client.Del(ctx, sessionKey(token)).Err()
}

func sessionKey(token string) string {
	return "auth:session:" + token
}
