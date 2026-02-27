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
	"math/rand"

	"github.com/gorilla/websocket"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
)

type Pos struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type ClientMsg struct {
	Type   string `json:"type"`
	UserID string `json:"userId,omitempty"`
	X      int    `json:"x,omitempty"`
	Y      int    `json:"y,omitempty"`
}

type ServerMsg struct {
	Type   string `json:"type"`
	Error  string `json:"error,omitempty"`
	World  string `json:"worldId,omitempty"`
	UserID string `json:"userId,omitempty"`
	Pos    *Pos   `json:"pos,omitempty"`
}

const presenceTTL = 90 * time.Second

func worldPlayersKey(worldID string) string { return fmt.Sprintf("world:%s:players", worldID) }
func worldPosKey(worldID string) string     { return fmt.Sprintf("world:%s:pos", worldID) }
func presenceKey(userID string) string      { return fmt.Sprintf("presence:user:%s", userID) }

func chooseSpawn(cfg config) Pos {
	return Pos{X: rand.Intn(cfg.width), Y: rand.Intn(cfg.height)}
}

func setPresence(ctx context.Context, rdb *redis.Client, cfg config, userID string, p Pos, status string) error {
	key := presenceKey(userID)

	fields := map[string]any{
		"status":         status,        // e.g. IN_WORLD
		"currentWorldId": cfg.worldID,    // runtime state
		"x":              p.X,
		"y":              p.Y,
		"playerId":       userID,         // if you later split IDs, change this
		"lastSeenAt":     time.Now().UTC().Format(time.RFC3339),
	}

	if err := rdb.HSet(ctx, key, fields).Err(); err != nil {
		return err
	}
	return rdb.Expire(ctx, key, presenceTTL).Err()
}

func removeFromWorld(ctx context.Context, rdb *redis.Client, cfg config, userID string) {
	_ = rdb.SRem(ctx, worldPlayersKey(cfg.worldID), userID).Err()
	_ = rdb.HDel(ctx, worldPosKey(cfg.worldID), userID).Err()
	_ = rdb.Del(ctx, presenceKey(userID)).Err()
}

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
	rand.Seed(time.Now().UnixNano())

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

		userID := ""
		joined := false
		pos := Pos{X: 0, Y: 0}

		defer func() {
			// On disconnect: clean up Redis membership/position/presence
			if joined && userID != "" {
				removeFromWorld(context.Background(), rdb, cfg, userID)
			}
		}()

		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}

			var msg ClientMsg
			if err := json.Unmarshal(payload, &msg); err != nil {
				_ = conn.WriteJSON(ServerMsg{Type: "error", Error: "invalid json"})
				continue
			}

			switch msg.Type {

			case "join":
				if msg.UserID == "" {
					_ = conn.WriteJSON(ServerMsg{Type: "error", Error: "missing userId"})
					continue
				}

				userID = msg.UserID
				pos = chooseSpawn(cfg)

				posBytes, _ := json.Marshal(pos)

				// 1) mark membership
				if err := rdb.SAdd(r.Context(), worldPlayersKey(cfg.worldID), userID).Err(); err != nil {
					_ = conn.WriteJSON(ServerMsg{Type: "error", Error: "redis SADD failed"})
					continue
				}
				// 2) store position
				if err := rdb.HSet(r.Context(), worldPosKey(cfg.worldID), userID, string(posBytes)).Err(); err != nil {
					_ = conn.WriteJSON(ServerMsg{Type: "error", Error: "redis HSET failed"})
					continue
				}
				// 3) runtime presence + TTL
				if err := setPresence(r.Context(), rdb, cfg, userID, pos, "IN_WORLD"); err != nil {
					_ = conn.WriteJSON(ServerMsg{Type: "error", Error: "redis presence failed"})
					continue
				}

				joined = true
				_ = conn.WriteJSON(ServerMsg{Type: "joined", World: cfg.worldID, UserID: userID, Pos: &pos})

			case "move":
				if !joined || userID == "" {
					_ = conn.WriteJSON(ServerMsg{Type: "error", Error: "must join first"})
					continue
				}

				// bounds check
				if msg.X < 0 || msg.X >= cfg.width || msg.Y < 0 || msg.Y >= cfg.height {
					_ = conn.WriteJSON(ServerMsg{Type: "error", Error: "out of bounds"})
					continue
				}

				pos = Pos{X: msg.X, Y: msg.Y}
				posBytes, _ := json.Marshal(pos)

				if err := rdb.HSet(r.Context(), worldPosKey(cfg.worldID), userID, string(posBytes)).Err(); err != nil {
					_ = conn.WriteJSON(ServerMsg{Type: "error", Error: "redis update failed"})
					continue
				}
				_ = setPresence(r.Context(), rdb, cfg, userID, pos, "IN_WORLD")

				_ = conn.WriteJSON(ServerMsg{Type: "moved", World: cfg.worldID, UserID: userID, Pos: &pos})

			case "ping":
				if joined && userID != "" {
					_ = setPresence(r.Context(), rdb, cfg, userID, pos, "IN_WORLD")
				}
				_ = conn.WriteJSON(ServerMsg{Type: "pong"})

			case "leave":
				if joined && userID != "" {
					removeFromWorld(r.Context(), rdb, cfg, userID)
				}
				_ = conn.WriteJSON(ServerMsg{Type: "left", World: cfg.worldID, UserID: userID})
				return

			default:
				_ = conn.WriteJSON(ServerMsg{Type: "error", Error: "unknown message type"})
			}
		}
	})

	addr := fmt.Sprintf(":%d", cfg.port)
	log.Printf("world-server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
