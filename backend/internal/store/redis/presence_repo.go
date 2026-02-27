package redisstore

import (
	"context"
	"errors"
	"net/http"
	"time"

	"cs-term-fighter/backend/internal/battle"
	"github.com/redis/go-redis/v9"
)

type PresenceRepo struct {
	client *redis.Client
	ttl    time.Duration
}

func NewPresenceRepo(client *redis.Client, ttl time.Duration) *PresenceRepo {
	return &PresenceRepo{client: client, ttl: ttl}
}

func (r *PresenceRepo) EnsureNotInBattle(ctx context.Context, userID string) error {
	status, err := r.client.HGet(ctx, presenceKey(userID), "status").Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	if status == "IN_BATTLE" {
		return battle.NewError(http.StatusConflict, "player is already in battle")
	}
	return nil
}

func (r *PresenceRepo) SetStatus(ctx context.Context, userID string, status string) error {
	if err := r.client.HSet(ctx, presenceKey(userID), map[string]any{
		"status":     status,
		"playerId":   userID,
		"lastSeenAt": time.Now().UTC().Format(time.RFC3339),
	}).Err(); err != nil {
		return err
	}
	return r.client.Expire(ctx, presenceKey(userID), r.ttl).Err()
}

func presenceKey(userID string) string {
	return "presence:user:" + userID
}
