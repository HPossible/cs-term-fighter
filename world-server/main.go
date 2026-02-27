package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	gamemap "cs-term-fighter/backend/map"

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
	tickMS    int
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
		tickMS:    mustAtoi(getEnv("WORLD_TICK_MS", "50"), 50),
	}
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

var playerSeq atomic.Uint64

type wsClientMessage struct {
	Type     string          `json:"type"`
	PlayerID string          `json:"playerId,omitempty"`
	Spawn    *wsSpawnPayload `json:"spawn,omitempty"`
	Input    *wsInputPayload `json:"input,omitempty"`
}

type wsSpawnPayload struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type wsInputPayload struct {
	Up    bool `json:"up"`
	Down  bool `json:"down"`
	Left  bool `json:"left"`
	Right bool `json:"right"`
}

func (p wsInputPayload) mask() gamemap.InputMask {
	var in gamemap.InputMask
	if p.Up {
		in |= gamemap.InUp
	}
	if p.Down {
		in |= gamemap.InDown
	}
	if p.Left {
		in |= gamemap.InLeft
	}
	if p.Right {
		in |= gamemap.InRight
	}
	return in
}

type worldMapPayload struct {
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	TileSize float64 `json:"tileSize"`
	Walkable []bool  `json:"walkable"`
}

type wsServerMessage struct {
	Type     string                 `json:"type"`
	Error    string                 `json:"error,omitempty"`
	WorldID  string                 `json:"worldId,omitempty"`
	PlayerID string                 `json:"playerId,omitempty"`
	Map      *worldMapPayload       `json:"map,omitempty"`
	Player   *gamemap.PlayerState   `json:"player,omitempty"`
	Snapshot *gamemap.WorldSnapshot `json:"snapshot,omitempty"`
	Tick     uint64                 `json:"tick,omitempty"`
}

type wsClient struct {
	conn     *websocket.Conn
	send     chan []byte
	playerID string
}

type registerCommand struct {
	client *wsClient
}

type unregisterCommand struct {
	client *wsClient
}

type addPlayerCommand struct {
	client      *wsClient
	requestedID string
	spawn       *gamemap.Vec2
}

type inputCommand struct {
	client *wsClient
	input  gamemap.InputMask
}

type disconnectCommand struct {
	client *wsClient
}

type worldHub struct {
	worldID      string
	world        *gamemap.AuthoritativeWorld
	mapState     worldMapPayload
	tickInterval time.Duration

	register   chan registerCommand
	unregister chan unregisterCommand
	addPlayer  chan addPlayerCommand
	setInput   chan inputCommand
	disconnect chan disconnectCommand

	clients        map[*wsClient]struct{}
	playerToClient map[string]*wsClient
}

func newWorldHub(worldID string, world *gamemap.AuthoritativeWorld, mapState worldMapPayload, tickInterval time.Duration) *worldHub {
	return &worldHub{
		worldID:        worldID,
		world:          world,
		mapState:       mapState,
		tickInterval:   tickInterval,
		register:       make(chan registerCommand, 256),
		unregister:     make(chan unregisterCommand, 256),
		addPlayer:      make(chan addPlayerCommand, 1024),
		setInput:       make(chan inputCommand, 4096),
		disconnect:     make(chan disconnectCommand, 1024),
		clients:        make(map[*wsClient]struct{}),
		playerToClient: make(map[string]*wsClient),
	}
}

func (h *worldHub) run(ctx context.Context) {
	ticker := time.NewTicker(h.tickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case cmd := <-h.register:
			h.clients[cmd.client] = struct{}{}
			h.sendToClient(cmd.client, wsServerMessage{
				Type:    "connected",
				WorldID: h.worldID,
				Map:     &h.mapState,
			})
		case cmd := <-h.unregister:
			h.removeClient(cmd.client)
		case cmd := <-h.addPlayer:
			h.handleAddPlayer(cmd)
		case cmd := <-h.setInput:
			if cmd.client.playerID == "" {
				h.sendToClient(cmd.client, wsServerMessage{
					Type:  "error",
					Error: "world: add player before sending input",
				})
				continue
			}
			if err := h.world.SetPlayerInput(cmd.client.playerID, cmd.input); err != nil {
				h.sendToClient(cmd.client, wsServerMessage{Type: "error", Error: err.Error()})
			}
		case cmd := <-h.disconnect:
			if cmd.client.playerID == "" {
				continue
			}
			playerID := cmd.client.playerID
			h.world.DisconnectPlayer(playerID)
			delete(h.playerToClient, playerID)
			cmd.client.playerID = ""
			h.sendToClient(cmd.client, wsServerMessage{
				Type:    "player_disconnected",
				WorldID: h.worldID,
			})
		case <-ticker.C:
			res := h.world.Tick(h.tickInterval.Seconds())
			h.broadcast(wsServerMessage{
				Type:     "world_tick",
				WorldID:  h.worldID,
				Map:      &h.mapState,
				Tick:     res.Tick,
				Snapshot: &res.Snapshot,
			})
		}
	}
}

func (h *worldHub) handleAddPlayer(cmd addPlayerCommand) {
	if cmd.client.playerID != "" {
		h.sendToClient(cmd.client, wsServerMessage{
			Type:  "error",
			Error: "world: client already has a player",
		})
		return
	}

	playerID := strings.TrimSpace(cmd.requestedID)
	if playerID == "" {
		playerID = fmt.Sprintf("p-%d", playerSeq.Add(1))
	}

	var (
		state gamemap.PlayerState
		err   error
	)
	if cmd.spawn != nil {
		state, err = h.world.AddPlayer(playerID, *cmd.spawn)
	} else {
		state, err = h.world.ConnectPlayer(playerID)
	}
	if err != nil {
		h.sendToClient(cmd.client, wsServerMessage{Type: "error", Error: err.Error()})
		return
	}

	cmd.client.playerID = playerID
	h.playerToClient[playerID] = cmd.client
	h.sendToClient(cmd.client, wsServerMessage{
		Type:     "player_added",
		WorldID:  h.worldID,
		PlayerID: playerID,
		Map:      &h.mapState,
		Player:   &state,
	})
}

func (h *worldHub) removeClient(c *wsClient) {
	if _, ok := h.clients[c]; !ok {
		return
	}
	delete(h.clients, c)
	if c.playerID != "" {
		h.world.DisconnectPlayer(c.playerID)
		delete(h.playerToClient, c.playerID)
		c.playerID = ""
	}
	close(c.send)
}

func (h *worldHub) broadcast(msg wsServerMessage) {
	payload, err := json.Marshal(msg)
	if err != nil {
		log.Printf("marshal broadcast failed: %v", err)
		return
	}
	for c := range h.clients {
		enqueuePayload(c, payload)
	}
}

func (h *worldHub) sendToClient(c *wsClient, msg wsServerMessage) {
	payload, err := json.Marshal(msg)
	if err != nil {
		log.Printf("marshal client message failed: %v", err)
		return
	}
	enqueuePayload(c, payload)
}

func sendDirect(c *wsClient, msg wsServerMessage) {
	payload, err := json.Marshal(msg)
	if err != nil {
		return
	}
	enqueuePayload(c, payload)
}

func enqueuePayload(c *wsClient, payload []byte) {
	defer func() {
		// Channel may be closed by hub unregister while another goroutine is reporting an error.
		_ = recover()
	}()
	select {
	case c.send <- payload:
	default:
	}
}

func buildMapPayload(g *gamemap.Grid) worldMapPayload {
	walkable := append([]bool(nil), g.Walkable...)
	return worldMapPayload{
		Width:    g.W,
		Height:   g.H,
		TileSize: g.TileSize,
		Walkable: walkable,
	}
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

	grid, err := gamemap.NewGrid(cfg.width, cfg.height, 1, true)
	if err != nil {
		log.Fatalf("failed to build world grid: %v", err)
	}
	world, err := gamemap.NewAuthoritativeWorld(grid, gamemap.AuthoritativeWorldConfig{})
	if err != nil {
		log.Fatalf("failed to construct authoritative world: %v", err)
	}

	tickInterval := time.Duration(cfg.tickMS) * time.Millisecond
	if tickInterval <= 0 {
		tickInterval = 50 * time.Millisecond
	}
	mapState := buildMapPayload(grid)
	hub := newWorldHub(cfg.worldID, world, mapState, tickInterval)
	go hub.run(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		checkCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		redisUp := rdb.Ping(checkCtx).Err() == nil
		snap := world.Snapshot()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":      "ok",
			"service":     "world-server",
			"worldId":     cfg.worldID,
			"worldWidth":  cfg.width,
			"worldHeight": cfg.height,
			"tickMs":      cfg.tickMS,
			"players":     len(snap.Players),
			"redis":       redisUp,
		})
	})

	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("websocket upgrade failed: %v", err)
			return
		}
		client := &wsClient{
			conn: conn,
			send: make(chan []byte, 128),
		}
		hub.register <- registerCommand{client: client}

		defer func() {
			hub.unregister <- unregisterCommand{client: client}
			_ = conn.Close()
		}()

		go func() {
			for payload := range client.send {
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
					_ = conn.Close()
					return
				}
			}
		}()

		conn.SetReadLimit(4 << 10) // 4KB

		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}

			var msg wsClientMessage
			if err := json.Unmarshal(payload, &msg); err != nil {
				sendDirect(client, wsServerMessage{
					Type:  "error",
					Error: "world: invalid json payload",
				})
				continue
			}

			switch msg.Type {
			case "add_player":
				var spawn *gamemap.Vec2
				if msg.Spawn != nil {
					spawn = &gamemap.Vec2{
						X: msg.Spawn.X,
						Y: msg.Spawn.Y,
					}
				}
				hub.addPlayer <- addPlayerCommand{
					client:      client,
					requestedID: msg.PlayerID,
					spawn:       spawn,
				}
			case "input":
				if msg.Input == nil {
					sendDirect(client, wsServerMessage{
						Type:  "error",
						Error: "world: missing input payload",
					})
					continue
				}
				hub.setInput <- inputCommand{
					client: client,
					input:  msg.Input.mask(),
				}
			case "disconnect":
				hub.disconnect <- disconnectCommand{client: client}
				return
			default:
				sendDirect(client, wsServerMessage{
					Type:  "error",
					Error: "world: unsupported message type",
				})
			}
		}
	})

	addr := fmt.Sprintf(":%d", cfg.port)
	log.Printf("world-server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
