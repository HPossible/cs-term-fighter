package main

import (
	"context"
	"cs-term-fighter/backend/auth"
	dbschema "cs-term-fighter/backend/db"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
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
	if err := dbschema.EnsureSchema(ctx, db); err != nil {
		log.Fatalf("schema initialization failed: %v", err)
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
	sessionRepo := redisstore.NewSessionRepo(redisClient)
	presenceRepo := redisstore.NewPresenceRepo(redisClient, battlePresenceTTL)
	userRepo := pgstore.NewUserRepo(db)
	termRepo := pgstore.NewTermRepo(db)
	battleHistoryRepo := pgstore.NewBattleRepo(db, userRepo)
	if err := userRepo.BackfillOwnedTermsLevelOne(ctx); err != nil {
		log.Fatalf("owned term backfill failed: %v", err)
	}
	if err := userRepo.BackfillRenameGolangTermToClaude(ctx); err != nil {
		log.Fatalf("term rename backfill failed: %v", err)
	}
	if err := userRepo.BackfillRenameRedisAndRecursionTerms(ctx); err != nil {
		log.Fatalf("redis/recursion rename backfill failed: %v", err)
	}
	if err := userRepo.SyncRosterCatalogDefinitions(ctx); err != nil {
		log.Fatalf("term definition sync failed: %v", err)
	}
	if err := userRepo.BackfillOwnedTermsCatalogStats(ctx); err != nil {
		log.Fatalf("owned term catalog stat backfill failed: %v", err)
	}
	if err := userRepo.BackfillOwnedTermsXPToCumulativeModel(ctx); err != nil {
		log.Fatalf("owned term xp backfill failed: %v", err)
	}

	hub := realtime.NewBattleHub()
	battleService := battle.NewService(battle.ServiceConfig{
		BattleStore:      battleRedisRepo,
		PresenceStore:    presenceRepo,
		RosterStore:      termRepo,
		WildOutcomeStore: userRepo,
		TermRestoreStore: userRepo,
		CompleteStore:    battleHistoryRepo,
		Broadcaster:      hub,
		RosterSize:       1,
		EloKFactor:       cfg.EloKFactor,
	})

	battleHandlers := handlers.NewBattleHandlers(battleService, termRepo, cfg.BattleDevMode)
	authHandlers := handlers.NewAuthHandlers(sessionRepo, presenceRepo)
	wsHandler := realtime.NewBattleWSHandler(battleService, hub)
	googleAuthHandlers := auth.NewHandlers(userRepo, sessionRepo, time.Duration(cfg.SessionTTLHours)*time.Hour)

	appRouter := apihttp.NewRouter(
		battleHandlers,
		authHandlers,
		wsHandler,
		db,
		redisClient,
		sessionRepo,
		cfg.FrontendOrigin,
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", handleRoot)
	mux.HandleFunc("GET /auth/google", googleAuthHandlers.HandleGoogleLogin)
	mux.HandleFunc("GET /auth/google/callback", googleAuthHandlers.HandleGoogleCallback)
	mux.Handle("/", appRouter)

	addr := fmt.Sprintf(":%d", cfg.Port)
	log.Printf("backend listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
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
