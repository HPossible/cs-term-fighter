// Redis could be used to store the inventory data for each player online

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	gamemap "cs-term-fighter/backend/map"

	"github.com/gorilla/websocket"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
)

// Configuration Reading
type config struct {
	port              int
	redisAddr         string
	worldID           string
	width             int
	height            int
	tickMS            int
	mapFile           string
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
		port:              mustAtoi(getEnv("PORT", "8080"), 8080),
		redisAddr:         getEnv("REDIS_ADDR", "localhost:6379"),
		worldID:           getEnv("WORLD_ID", "world-1"),
		width:             mustAtoi(getEnv("WORLD_WIDTH", "100"), 100),
		height:            mustAtoi(getEnv("WORLD_HEIGHT", "100"), 100),
		tickMS:            mustAtoi(getEnv("WORLD_TICK_MS", "120"), 120),
		mapFile:           strings.TrimSpace(getEnv("WORLD_MAP_FILE", "assets/map.txt")),
	}
}








// Gorilla websocket configuration, allow upgrading HTTP server to WS
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// Server side counter to assign player ID to new player, starts from 0
var playerSeq atomic.Uint64







type wsClientMessage struct {
	Type     string          `json:"type"`
	Input    *wsInputPayload `json:"input,omitempty"`
}

type wsInputPayload struct {
	Up    bool `json:"up"`
	Down  bool `json:"down"`
	Left  bool `json:"left"`
	Right bool `json:"right"`
}

type wsClient struct {
	conn     *websocket.Conn
	send     chan []byte
	playerID string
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

type wsMapState struct {
	Width    int      `json:"width"`
	Height   int      `json:"height"`
	TileSize float64  `json:"tileSize"`
	Walkable []bool   `json:"walkable"`
	Rows     []string `json:"rows"`
	Text     string   `json:"text"`
}

type wsServerMessage struct {
	Type     string                 `json:"type"`
	Error    string                 `json:"error,omitempty"`
	WorldID  string                 `json:"worldId,omitempty"`
	PlayerID string                 `json:"playerId,omitempty"`
	Map      *wsMapState            `json:"map,omitempty"`
	Player   *gamemap.PlayerState   `json:"player,omitempty"`
	Snapshot *gamemap.WorldSnapshot `json:"snapshot,omitempty"`
	Tick     uint64                 `json:"tick,omitempty"`
}


type registerCommand struct {
	client      *wsClient
	requestedID string
	tile        *gamemap.TilePos
}

type unregisterCommand struct {
	client *wsClient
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
	mapState     *wsMapState
	tickInterval time.Duration

	// Channels are communication endpoints through which other goroutines send requests to it.
	// The type following the chan declaration refers to the type of input value for that particular channel.
	register   chan registerCommand
	unregister chan unregisterCommand
	setInput   chan inputCommand
	disconnect chan disconnectCommand


	clients        map[*wsClient]struct{}
	playerToClient map[string]*wsClient
}














func newWorldHub(worldID string, world *gamemap.AuthoritativeWorld, mapState *wsMapState, tickInterval time.Duration) *worldHub {
	return &worldHub{
		worldID:        worldID,
		world:          world,
		mapState:       mapState,
		tickInterval:   tickInterval,
		register:       make(chan registerCommand, 256),
		unregister:     make(chan unregisterCommand, 256),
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
				Map:     h.mapState,
			})
			h.handleRegister(cmd)
		case cmd := <-h.unregister:
			h.removeClient(cmd.client)
		case cmd := <-h.setInput:
			if cmd.client.playerID == "" {
				h.sendToClient(cmd.client, wsServerMessage{
					Type:  "error",
					Error: "world: player not registered",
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
				Tick:     res.Tick,
				Snapshot: &res.Snapshot,
			})
		}
	}
}

func (h *worldHub) handleRegister(cmd registerCommand) {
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
	if cmd.tile != nil {
		state, err = h.world.AddPlayerAtTile(playerID, *cmd.tile)
	} else {
		state, err = h.world.AddPlayer(playerID)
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
		Map:      h.mapState,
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

// enqueuePayload creates an async send queue per client
//  1. It decouples prodcucers from socket writes: hub logic just enqueues; writer goroutine owns actual writes.
//  2. Prevents hub blocking on slow clients: if the client consumes slowly and pipe block, we drop the updates instead of stalling server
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

func tileKindToASCII(kind gamemap.TileKind) byte {
	switch kind {
	case gamemap.TileWall:
		return '#'
	case gamemap.TilePath:
		return '.'
	case gamemap.TileGrass:
		return 'G'
	case gamemap.TileWater:
		return '~'
	case gamemap.TileHouseFloor:
		return 'H'
	case gamemap.TileDoor:
		return 'D'
	default:
		return '.'
	}
}

func mapRowsFromStationary(m *gamemap.StationaryMap) []string {
	rows := make([]string, m.H)
	for y := 0; y < m.H; y++ {
		row := make([]byte, m.W)
		for x := 0; x < m.W; x++ {
			row[x] = tileKindToASCII(m.Tiles[y][x])
		}
		rows[y] = string(row)
	}
	return rows
}

func mapTextFromRows(width, height int, tileSize float64, rows []string) string {
	return fmt.Sprintf("%d\n%d\n%g\n%s\n", width, height, tileSize, strings.Join(rows, "\n"))
}

func buildWSMapState(m *gamemap.StationaryMap) *wsMapState {
	rows := mapRowsFromStationary(m)
	return &wsMapState{
		Width:    m.W,
		Height:   m.H,
		TileSize: m.TileSize,
		Walkable: append([]bool(nil), m.Walkable...),
		Rows:     rows,
		Text:     mapTextFromRows(m.W, m.H, m.TileSize, rows),
	}
}

func loadStationaryMap(worldID, configuredPath string) (*gamemap.StationaryMap, string, error) {
	mapPath := strings.TrimSpace(configuredPath)
	if mapPath == "" {
		return nil, "", nil
	}

	m, err := gamemap.NewStationaryMap(worldID, mapPath)
	if err == nil {
		return m, mapPath, nil
	}
	if filepath.IsAbs(mapPath) {
		return nil, "", err
	}

	fallbackPath := filepath.Join("..", mapPath)
	m, fallbackErr := gamemap.NewStationaryMap(worldID, fallbackPath)
	if fallbackErr == nil {
		return m, fallbackPath, nil
	}

	return nil, "", fmt.Errorf("%w (fallback %q failed: %v)", err, fallbackPath, fallbackErr)
}

func parseOptionalSpawnTile(rawX, rawY string) (*gamemap.TilePos, error) {
	rawX = strings.TrimSpace(rawX)
	rawY = strings.TrimSpace(rawY)

	if rawX == "" && rawY == "" {
		return nil, nil
	}
	if rawX == "" || rawY == "" {
		return nil, fmt.Errorf("world: spawnX and spawnY must both be provided")
	}

	x, err := strconv.Atoi(rawX)
	if err != nil {
		return nil, fmt.Errorf("world: invalid spawnX %q", rawX)
	}
	y, err := strconv.Atoi(rawY)
	if err != nil {
		return nil, fmt.Errorf("world: invalid spawnY %q", rawY)
	}

	tile := gamemap.TilePos{X: x, Y: y}
	return &tile, nil
}

func makeWSHandler(hub *worldHub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		requestedID := strings.TrimSpace(r.URL.Query().Get("playerId"))
		spawnTile, err := parseOptionalSpawnTile(
			r.URL.Query().Get("spawnX"),
			r.URL.Query().Get("spawnY"),
		)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		// Turning HTTP request to web socket handshake (conn is the new websocket)
		// A new wsClient initialized and is registered in hub
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("websocket upgrade failed: %v", err)
			return
		}
		client := &wsClient{
			conn: conn,
			send: make(chan []byte, 128),
		}
		hub.register <- registerCommand{
			client:      client,
			requestedID: requestedID,
			tile:        spawnTile,
		}

		defer func() {
			hub.unregister <- unregisterCommand{client: client}
			_ = conn.Close()
		}()

		// A writter goroutine for each client is spawned, it writes the payload for each wsClient object to client.
		// Writes as long the wsClient.send channel is open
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
	}
}

func main() {
	// Loads environment variables and setup configuration.
	_ = godotenv.Load()
	cfg := loadConfig()
	ctx := context.Background()

	// Redis client object setup
	rdb := redis.NewClient(&redis.Options{Addr: cfg.redisAddr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("redis unavailable at startup: %v", err)
	}

	// Backend world map initialization.
	var world *gamemap.AuthoritativeWorld
	var mapState *wsMapState

	staticMap, mapPathUsed, err := loadStationaryMap(cfg.worldID, cfg.mapFile)
	if err != nil {
		log.Fatalf("failed to load stationary map: %v", err)
	}

	if staticMap != nil {
		world, err = gamemap.NewAuthoritativeWorldFromStationaryMap(staticMap, gamemap.AuthoritativeWorldConfig{})
		if err != nil {
			log.Fatalf("failed to construct authoritative world from map file %q: %v", mapPathUsed, err)
		}
		mapState = buildWSMapState(world.Grid())
		log.Printf("world map loaded from %q (%dx%d, tileSize=%g)", mapPathUsed, mapState.Width, mapState.Height, mapState.TileSize)
	} else {
		world, err = gamemap.NewAuthoritativeWorld(
			cfg.worldID,
			cfg.width,
			cfg.height,
			1,
			true,
			gamemap.AuthoritativeWorldConfig{},
		)
		if err != nil {
			log.Fatalf("failed to construct authoritative world: %v", err)
		}
		mapState = buildWSMapState(world.Grid())
	}
	worldGrid := world.Grid()

	tickInterval := time.Duration(cfg.tickMS) * time.Millisecond
	if tickInterval <= 0 {
		tickInterval = 50 * time.Millisecond
	}

	// Initialized a shared hub goroutine that manages all ws clients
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
			"worldWidth":  worldGrid.W,
			"worldHeight": worldGrid.H,
			"tickMs":      cfg.tickMS,
			"players":     len(snap.Players),
			"redis":       redisUp,
		})
	})

	// Each client gets its own handler goroutine for each /ws request
	mux.HandleFunc("/ws", makeWSHandler(hub))

	addr := fmt.Sprintf(":%d", cfg.port)
	log.Printf("world-server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
