package apihttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cs-term-fighter/backend/internal/http/handlers"
	"cs-term-fighter/backend/internal/http/middleware"
	"cs-term-fighter/backend/internal/realtime"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func NewRouter(
	battleHandlers *handlers.BattleHandlers,
	authHandlers *handlers.AuthHandlers,
	wsHandler *realtime.BattleWSHandler,
	db *pgxpool.Pool,
	redisClient *redis.Client,
	sessionStore middleware.SessionStore,
	frontendOrigin string,
) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc("POST /api/dev/wild-battles", battleHandlers.HandleCreateDevWildBattle)
	mux.HandleFunc("GET /api/dev/battle-users", battleHandlers.HandleListDevBattleUsers)
	mux.HandleFunc("GET /api/internal/wild-terms", battleHandlers.HandleListInternalWildTerms)
	mux.HandleFunc("GET /api/auth/me", authHandlers.HandleMe)
	mux.HandleFunc("POST /api/auth/logout", authHandlers.HandleLogout)
	mux.HandleFunc("GET /api/battles/{battleId}", battleHandlers.HandleGetBattle)
	mux.HandleFunc("POST /api/battles/{battleId}/actions", battleHandlers.HandleSubmitAction)
	mux.HandleFunc("POST /api/battles/{battleId}/select-active-term", battleHandlers.HandleSelectActiveTerm)
	mux.HandleFunc("POST /api/battles/{battleId}/forfeit", battleHandlers.HandleForfeit)
	mux.HandleFunc("GET /ws/battles/{battleId}", wsHandler.Handle)
	mux.HandleFunc("GET /api/inventory", battleHandlers.HandleGetInventory)

	return withCORS(middleware.AttachSessionUser(sessionStore, mux), frontendOrigin)
}

func withCORS(next http.Handler, frontendOrigin string) http.Handler {
	allowedOrigins := parseAllowedOrigins(frontendOrigin)
	if len(allowedOrigins) == 0 {
		allowedOrigins = map[string]struct{}{
			"http://localhost:5173": {},
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestOriginRaw := strings.TrimSpace(r.Header.Get("Origin"))
		requestOrigin := normalizeOrigin(requestOriginRaw)
		if requestOrigin != "" {
			if _, ok := allowedOrigins[requestOrigin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", requestOriginRaw)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Vary", "Origin")
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func parseAllowedOrigins(raw string) map[string]struct{} {
	allowed := map[string]struct{}{}
	for _, part := range strings.Split(raw, ",") {
		origin := normalizeOrigin(part)
		if origin == "" {
			continue
		}
		allowed[origin] = struct{}{}
	}
	return allowed
}

func normalizeOrigin(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	trimmed = strings.TrimSuffix(trimmed, "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return strings.ToLower(trimmed)
	}
	normalized := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
	if parsed.Port() == "" {
		return normalized
	}
	return normalized
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
