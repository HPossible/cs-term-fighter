package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gorilla/websocket"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
)

type config struct {
	port      int
	redisAddr string
	worldID   string
	width     int
	height    int
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func mustAtoi(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func loadConfig() config {
	return config{
		port:      mustAtoi(getEnv("PORT", "8080"), 8080),
		redisAddr: getEnv("REDIS_ADDR", "localhost:6379"),
		worldID:   getEnv("WORLD_ID", "world-1"),
		width:     mustAtoi(getEnv("WORLD_WIDTH", "100"), 100),
		height:    mustAtoi(getEnv("WORLD_HEIGHT", "100"), 100),
	}
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

func main() {
	_ = godotenv.Load()
	cfg := loadConfig()
	ctx := context.Background()

	rdb := redis.NewClient(&redis.Options{Addr: cfg.redisAddr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("redis unavailable at startup: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		checkCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		redisUp := rdb.Ping(checkCtx).Err() == nil

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":      "ok",
			"service":     "world-server",
			"worldId":     cfg.worldID,
			"worldWidth":  cfg.width,
			"worldHeight": cfg.height,
			"redis":       redisUp,
		})
	})

	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("websocket upgrade failed: %v", err)
			return
		}
		defer conn.Close()

		for {
			msgType, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if err := conn.WriteMessage(msgType, payload); err != nil {
				return
			}
		}
	})

	addr := fmt.Sprintf(":%d", cfg.port)
	log.Printf("world-server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
