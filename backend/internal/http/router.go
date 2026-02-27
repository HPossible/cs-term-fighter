package apihttp

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"cs-term-fighter/backend/internal/http/handlers"
	"cs-term-fighter/backend/internal/realtime"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func NewRouter(battleHandlers *handlers.BattleHandlers, wsHandler *realtime.BattleWSHandler, db *pgxpool.Pool, redisClient *redis.Client) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"message": "cstermfighter API",
		})
	})

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		dbUp := db.Ping(ctx) == nil
		redisUp := redisClient.Ping(ctx).Err() == nil
		status := "ok"
		code := http.StatusOK
		if !dbUp || !redisUp {
			status = "degraded"
			code = http.StatusServiceUnavailable
		}

		writeJSON(w, code, map[string]any{
			"status":  status,
			"service": "backend",
			"db":      dbUp,
			"redis":   redisUp,
		})
	})

	mux.HandleFunc("POST /api/dev/battles", battleHandlers.HandleCreateDevBattle)
	mux.HandleFunc("GET /api/battles/{battleId}", battleHandlers.HandleGetBattle)
	mux.HandleFunc("POST /api/battles/{battleId}/actions", battleHandlers.HandleSubmitAction)
	mux.HandleFunc("POST /api/battles/{battleId}/select-active-term", battleHandlers.HandleSelectActiveTerm)
	mux.HandleFunc("POST /api/battles/{battleId}/forfeit", battleHandlers.HandleForfeit)
	mux.HandleFunc("GET /ws/battles/{battleId}", wsHandler.Handle)

	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-User-Id")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
