package main

import (
	"context"
	"fmt"
	"cs-term-fighter/backend/auth"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"cs-term-fighter/backend/internal/battle"
	"cs-term-fighter/backend/internal/config"
	apihttp "cs-term-fighter/backend/internal/http"
	"cs-term-fighter/backend/internal/http/handlers"
	"cs-term-fighter/backend/internal/realtime"
	pgstore "cs-term-fighter/backend/internal/store/postgres"
	redisstore "cs-term-fighter/backend/internal/store/redis"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	battleStateTTL    = 24 * time.Hour
	battlePresenceTTL = 6 * time.Hour
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to postgres: %v", err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		log.Fatalf("postgres ping failed: %v", err)
	}

	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		log.Fatalf("invalid REDIS_URL: %v", err)
	}
	redisClient := redis.NewClient(redisOpts)
	defer redisClient.Close()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Fatalf("redis ping failed: %v", err)
	}

	battleRedisRepo := redisstore.NewBattleRepo(redisClient, battleStateTTL)
	presenceRepo := redisstore.NewPresenceRepo(redisClient, battlePresenceTTL)
	userRepo := pgstore.NewUserRepo(db)
	termRepo := pgstore.NewTermRepo(db)
	battleHistoryRepo := pgstore.NewBattleRepo(db, userRepo)

	hub := realtime.NewBattleHub()
	battleService := battle.NewService(battle.ServiceConfig{
		BattleStore:   battleRedisRepo,
		PresenceStore: presenceRepo,
		RosterStore:   termRepo,
		CompleteStore: battleHistoryRepo,
		Broadcaster:   hub,
		RosterSize:    3,
		EloKFactor:    cfg.EloKFactor,
	})

	battleHandlers := handlers.NewBattleHandlers(battleService, cfg.BattleDevMode)
	wsHandler := realtime.NewBattleWSHandler(battleService, hub)

	appRouter := apihttp.NewRouter(battleHandlers, wsHandler, db, redisClient)
	authHandler := &auth.Handler{DB: db}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", handleRoot)
	mux.HandleFunc("GET /auth/google", auth.HandleGoogleLogin)
	mux.HandleFunc("GET /auth/google/callback", authHandler.HandleGoogleCallback)
	mux.HandleFunc("GET /auth/me", authHandler.HandleSessionCheck)
	mux.Handle("/", appRouter)

	addr := fmt.Sprintf(":%d", cfg.Port)
	log.Printf("backend listening on %s", addr)
	if err := http.ListenAndServe(addr, withFrontendCORS(mux)); err != nil {
		log.Fatal(err)
	}
}

func handleRoot(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"message": "cstermfighter API",
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func withFrontendCORS(next http.Handler) http.Handler {
	origin := os.Getenv("FRONTEND_ORIGIN")
	if origin == "" {
		origin = "http://localhost:5173"
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqOrigin := r.Header.Get("Origin")
		if reqOrigin == origin {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-User-Id")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
