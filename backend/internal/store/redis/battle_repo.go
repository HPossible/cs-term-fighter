package redisstore

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"cs-term-fighter/backend/internal/battle"
	"github.com/redis/go-redis/v9"
)

type BattleRepo struct {
	client *redis.Client
	ttl    time.Duration
}

func NewBattleRepo(client *redis.Client, ttl time.Duration) *BattleRepo {
	return &BattleRepo{client: client, ttl: ttl}
}

func (r *BattleRepo) SaveState(ctx context.Context, state *battle.BattleState) error {
	payload, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return r.client.Set(ctx, battleKey(state.BattleID), payload, r.ttl).Err()
}

func (r *BattleRepo) LoadState(ctx context.Context, battleID string) (*battle.BattleState, error) {
	if battleID == "" {
		return nil, battle.NewError(http.StatusBadRequest, "battleId is required")
	}
	payload, err := r.client.Get(ctx, battleKey(battleID)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, battle.NewError(http.StatusNotFound, "battle not found")
		}
		return nil, err
	}
	var state battle.BattleState
	if err := json.Unmarshal(payload, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

func battleKey(battleID string) string {
	return "battle:active:" + battleID
}
