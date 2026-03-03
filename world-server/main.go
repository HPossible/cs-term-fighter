package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	gamemap "cs-term-fighter/backend/map"

	"github.com/gorilla/websocket"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
)

const (
	defaultBackendAPIBaseURL     = "http://localhost:3001"
	defaultBattleInitTimeout     = 2 * time.Second
	defaultWildPokemonMaxActive  = 5
	defaultWildRespawnMinSeconds = 45
	defaultWildRespawnMaxSeconds = 120
	defaultWorldPort             = 8080
	defaultWorldWidth            = 100
	defaultWorldHeight           = 100
	defaultWorldTickMS           = 120
	defaultRedisAddr             = "localhost:6379"
	defaultWorldID               = "world-1"
	defaultWorldMapFile          = "assets/map.txt"
)

var defaultWildPokemonSpecies = []string{
	"Bulbasaur",
	"Charmander",
	"Squirtle",
	"Pikachu",
	"Eevee",
}

var defaultWildOpponentIDs = []string{
	"33333333-3333-3333-3333-333333333331",
	"33333333-3333-3333-3333-333333333332",
	"33333333-3333-3333-3333-333333333333",
	"33333333-3333-3333-3333-333333333334",
	"33333333-3333-3333-3333-333333333335",
}

// Configuration Reading
type config struct {
	port                   int
	redisAddr              string
	worldID                string
	width                  int
	height                 int
	tickMS                 int
	mapFile                string
	backendAPIBaseURL      string
	wildPokemonMaxActive   int
	wildRespawnMinSeconds  int
	wildRespawnMaxSeconds  int
	wildPokemonSpecies     []string
	wildPokemonOpponentIDs []string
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

func parseCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	clean := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if _, exists := seen[item]; exists {
			continue
		}
		seen[item] = struct{}{}
		clean = append(clean, item)
	}
	return clean
}

func cloneStringSlice(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	return append([]string(nil), items...)
}

func loadConfig() config {
	species := parseCSV(getEnv("WILD_POKEMON_SPECIES", strings.Join(defaultWildPokemonSpecies, ",")))
	if len(species) == 0 {
		species = cloneStringSlice(defaultWildPokemonSpecies)
	}

	opponents := parseCSV(getEnv("WILD_POKEMON_OPPONENT_IDS", strings.Join(defaultWildOpponentIDs, ",")))
	if len(opponents) == 0 {
		opponents = cloneStringSlice(defaultWildOpponentIDs)
	}

	return config{
		port:                   mustAtoi(getEnv("PORT", strconv.Itoa(defaultWorldPort)), defaultWorldPort),
		redisAddr:              getEnv("REDIS_ADDR", defaultRedisAddr),
		worldID:                getEnv("WORLD_ID", defaultWorldID),
		width:                  mustAtoi(getEnv("WORLD_WIDTH", strconv.Itoa(defaultWorldWidth)), defaultWorldWidth),
		height:                 mustAtoi(getEnv("WORLD_HEIGHT", strconv.Itoa(defaultWorldHeight)), defaultWorldHeight),
		tickMS:                 mustAtoi(getEnv("WORLD_TICK_MS", strconv.Itoa(defaultWorldTickMS)), defaultWorldTickMS),
		mapFile:                strings.TrimSpace(getEnv("WORLD_MAP_FILE", defaultWorldMapFile)),
		backendAPIBaseURL:      strings.TrimSpace(getEnv("BACKEND_API_BASE_URL", defaultBackendAPIBaseURL)),
		wildPokemonMaxActive:   mustAtoi(getEnv("WILD_POKEMON_MAX_ACTIVE", strconv.Itoa(defaultWildPokemonMaxActive)), defaultWildPokemonMaxActive),
		wildRespawnMinSeconds:  mustAtoi(getEnv("WILD_POKEMON_RESPAWN_MIN_SEC", strconv.Itoa(defaultWildRespawnMinSeconds)), defaultWildRespawnMinSeconds),
		wildRespawnMaxSeconds:  mustAtoi(getEnv("WILD_POKEMON_RESPAWN_MAX_SEC", strconv.Itoa(defaultWildRespawnMaxSeconds)), defaultWildRespawnMaxSeconds),
		wildPokemonSpecies:     species,
		wildPokemonOpponentIDs: opponents,
	}
}

// Gorilla websocket configuration, allow upgrading HTTP server to WS
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// Server-side counters used for deterministic IDs in dev/testing.
var playerSeq atomic.Uint64
var wildPokemonSeq atomic.Uint64

type wsClientMessage struct {
	Type  string          `json:"type"`
	Input *wsInputPayload `json:"input,omitempty"`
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

type wsWildPokemon struct {
	ID      string          `json:"id"`
	Species string          `json:"species"`
	Tile    gamemap.TilePos `json:"tile"`
}

type wsServerMessage struct {
	Type     string                 `json:"type"`
	Error    string                 `json:"error,omitempty"`
	WorldID  string                 `json:"worldId,omitempty"`
	PlayerID string                 `json:"playerId,omitempty"`
	BattleID string                 `json:"battleId,omitempty"`
	Map      *wsMapState            `json:"map,omitempty"`
	Player   *gamemap.PlayerState   `json:"player,omitempty"`
	Pokemon  *wsWildPokemon         `json:"pokemon,omitempty"`
	Pokemons []wsWildPokemon        `json:"pokemons,omitempty"`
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

type battleStarter interface {
	CreateBattle(ctx context.Context, playerID, opponentID string) (string, error)
}

type createBattleRequest struct {
	PlayerAID string `json:"playerAId"`
	PlayerBID string `json:"playerBId"`
}

type createBattleResponse struct {
	BattleID string `json:"battleId"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type httpBattleStarter struct {
	baseURL string
	client  *http.Client
}

func newHTTPBattleStarter(baseURL string) *httpBattleStarter {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return &httpBattleStarter{
		baseURL: trimmed,
		client: &http.Client{
			Timeout: defaultBattleInitTimeout,
		},
	}
}

func (s *httpBattleStarter) CreateBattle(ctx context.Context, playerID, opponentID string) (string, error) {
	if s == nil || s.baseURL == "" {
		return "", fmt.Errorf("world: battle starter is not configured")
	}

	body, err := json.Marshal(createBattleRequest{PlayerAID: playerID, PlayerBID: opponentID})
	if err != nil {
		return "", fmt.Errorf("marshal create battle payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/api/dev/battles", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build create battle request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		payload, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		var errPayload errorResponse
		if err := json.Unmarshal(payload, &errPayload); err == nil && strings.TrimSpace(errPayload.Error) != "" {
			return "", fmt.Errorf("create battle failed: %s", strings.TrimSpace(errPayload.Error))
		}
		if len(payload) > 0 {
			return "", fmt.Errorf("create battle failed with status %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
		}
		return "", fmt.Errorf("create battle failed with status %d", resp.StatusCode)
	}

	var result createBattleResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode create battle response: %w", err)
	}
	if strings.TrimSpace(result.BattleID) == "" {
		return "", fmt.Errorf("create battle response missing battleId")
	}

	return result.BattleID, nil
}

type worldHubConfig struct {
	maxWildPokemon    int
	wildRespawnMin    time.Duration
	wildRespawnMax    time.Duration
	wildSpecies       []string
	wildOpponentIDs   []string
	battleStarter     battleStarter
	rng               *rand.Rand
	now               func() time.Time
	battleInitTimeout time.Duration
}

func (c worldHubConfig) normalize() worldHubConfig {
	if c.maxWildPokemon < 0 {
		c.maxWildPokemon = 0
	}

	if c.wildRespawnMin <= 0 {
		c.wildRespawnMin = time.Duration(defaultWildRespawnMinSeconds) * time.Second
	}
	if c.wildRespawnMax <= 0 {
		c.wildRespawnMax = time.Duration(defaultWildRespawnMaxSeconds) * time.Second
	}
	if c.wildRespawnMax < c.wildRespawnMin {
		c.wildRespawnMax = c.wildRespawnMin
	}

	c.wildSpecies = parseCSV(strings.Join(c.wildSpecies, ","))
	if len(c.wildSpecies) == 0 {
		c.wildSpecies = cloneStringSlice(defaultWildPokemonSpecies)
	}

	c.wildOpponentIDs = parseCSV(strings.Join(c.wildOpponentIDs, ","))

	if c.rng == nil {
		c.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	if c.now == nil {
		c.now = time.Now
	}
	if c.battleInitTimeout <= 0 {
		c.battleInitTimeout = defaultBattleInitTimeout
	}

	return c
}

type worldHub struct {
	worldID      string
	world        *gamemap.AuthoritativeWorld
	mapState     *wsMapState
	tickInterval time.Duration

	register   chan registerCommand
	unregister chan unregisterCommand
	setInput   chan inputCommand
	disconnect chan disconnectCommand

	clients        map[*wsClient]struct{}
	playerToClient map[string]*wsClient

	maxWildPokemon    int
	wildRespawnMin    time.Duration
	wildRespawnMax    time.Duration
	wildSpecies       []string
	wildOpponentIDs   []string
	battleStarter     battleStarter
	battleInitTimeout time.Duration
	now               func() time.Time
	rng               *rand.Rand
	wildPokemons      map[string]wsWildPokemon
	wildRespawnDue    []time.Time
}

func newWorldHub(worldID string, world *gamemap.AuthoritativeWorld, mapState *wsMapState, tickInterval time.Duration) *worldHub {
	return newWorldHubWithConfig(worldID, world, mapState, tickInterval, worldHubConfig{})
}

func newWorldHubWithConfig(worldID string, world *gamemap.AuthoritativeWorld, mapState *wsMapState, tickInterval time.Duration, cfg worldHubConfig) *worldHub {
	cfg = cfg.normalize()

	h := &worldHub{
		worldID:           worldID,
		world:             world,
		mapState:          mapState,
		tickInterval:      tickInterval,
		register:          make(chan registerCommand, 256),
		unregister:        make(chan unregisterCommand, 256),
		setInput:          make(chan inputCommand, 4096),
		disconnect:        make(chan disconnectCommand, 1024),
		clients:           make(map[*wsClient]struct{}),
		playerToClient:    make(map[string]*wsClient),
		maxWildPokemon:    cfg.maxWildPokemon,
		wildRespawnMin:    cfg.wildRespawnMin,
		wildRespawnMax:    cfg.wildRespawnMax,
		wildSpecies:       append([]string(nil), cfg.wildSpecies...),
		wildOpponentIDs:   append([]string(nil), cfg.wildOpponentIDs...),
		battleStarter:     cfg.battleStarter,
		battleInitTimeout: cfg.battleInitTimeout,
		now:               cfg.now,
		rng:               cfg.rng,
		wildPokemons:      make(map[string]wsWildPokemon),
		wildRespawnDue:    make([]time.Time, 0),
	}

	if h.maxWildPokemon > 0 {
		h.fillWildPokemonToCapLocked(h.world.Snapshot())
	}

	return h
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
				Type:     "connected",
				WorldID:  h.worldID,
				Map:      h.mapState,
				Pokemons: h.snapshotWildPokemons(),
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
			now := h.now().UTC()

			h.handleWildPokemonEncounters(ctx, res.Updates, now)
			h.processDueWildRespawns(res.Snapshot, now)

			h.broadcast(wsServerMessage{
				Type:     "world_tick",
				WorldID:  h.worldID,
				Tick:     res.Tick,
				Snapshot: &res.Snapshot,
				Pokemons: h.snapshotWildPokemons(),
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
		Pokemons: h.snapshotWildPokemons(),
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

func (h *worldHub) handleWildPokemonEncounters(ctx context.Context, updates []gamemap.PlayerTickUpdate, now time.Time) {
	if len(h.wildPokemons) == 0 {
		return
	}
	if h.battleStarter == nil {
		return
	}
	if len(h.wildOpponentIDs) == 0 {
		return
	}

	for _, update := range updates {
		if !update.EnteredNewTile {
			continue
		}

		pokemon, ok := h.findWildPokemonByTile(update.Tile)
		if !ok {
			continue
		}

		battleID, opponentID, err := h.startWildBattle(ctx, update.ID)
		if err != nil {
			log.Printf("wild battle init failed (player=%s pokemon=%s): %v", update.ID, pokemon.Species, err)
			continue
		}

		delete(h.wildPokemons, pokemon.ID)
		h.scheduleWildRespawnLocked(now)

		if client, exists := h.playerToClient[update.ID]; exists {
			captured := pokemon
			h.sendToClient(client, wsServerMessage{
				Type:     "wild_battle_started",
				WorldID:  h.worldID,
				PlayerID: update.ID,
				BattleID: battleID,
				Pokemon:  &captured,
			})
		}

		log.Printf(
			"wild pokemon captured: player=%s pokemon=%s pokemonId=%s opponent=%s battle=%s",
			update.ID,
			pokemon.Species,
			pokemon.ID,
			opponentID,
			battleID,
		)
	}
}

func (h *worldHub) startWildBattle(ctx context.Context, playerID string) (battleID string, opponentID string, err error) {
	if h.battleStarter == nil {
		return "", "", fmt.Errorf("world: battle starter is not configured")
	}

	attemptOrder := h.rng.Perm(len(h.wildOpponentIDs))
	var lastErr error
	for _, idx := range attemptOrder {
		candidate := h.wildOpponentIDs[idx]
		if candidate == "" || candidate == playerID {
			continue
		}

		callCtx, cancel := context.WithTimeout(ctx, h.battleInitTimeout)
		battleID, callErr := h.battleStarter.CreateBattle(callCtx, playerID, candidate)
		cancel()
		if callErr != nil {
			lastErr = callErr
			continue
		}

		return battleID, candidate, nil
	}

	if lastErr != nil {
		return "", "", lastErr
	}
	return "", "", fmt.Errorf("world: no eligible wild opponent is configured")
}

func (h *worldHub) findWildPokemonByTile(tile gamemap.TilePos) (wsWildPokemon, bool) {
	for _, pokemon := range h.wildPokemons {
		if pokemon.Tile == tile {
			return pokemon, true
		}
	}
	return wsWildPokemon{}, false
}

func (h *worldHub) fillWildPokemonToCapLocked(snapshot gamemap.WorldSnapshot) {
	for len(h.wildPokemons) < h.maxWildPokemon {
		if !h.spawnOneWildPokemonLocked(snapshot) {
			return
		}
	}
}

func (h *worldHub) spawnOneWildPokemonLocked(snapshot gamemap.WorldSnapshot) bool {
	if h.maxWildPokemon <= 0 || len(h.wildSpecies) == 0 {
		return false
	}

	candidates := h.availableWildSpawnTiles(snapshot)
	if len(candidates) == 0 {
		return false
	}

	tile := candidates[h.rng.Intn(len(candidates))]
	species := h.wildSpecies[h.rng.Intn(len(h.wildSpecies))]
	pokemonID := fmt.Sprintf("wild-%d", wildPokemonSeq.Add(1))

	h.wildPokemons[pokemonID] = wsWildPokemon{
		ID:      pokemonID,
		Species: species,
		Tile:    tile,
	}
	return true
}

func (h *worldHub) availableWildSpawnTiles(snapshot gamemap.WorldSnapshot) []gamemap.TilePos {
	occupied := make(map[gamemap.TilePos]struct{}, len(snapshot.Occupancy)+len(h.wildPokemons))
	for _, occ := range snapshot.Occupancy {
		occupied[occ.Tile] = struct{}{}
	}
	for _, pokemon := range h.wildPokemons {
		occupied[pokemon.Tile] = struct{}{}
	}

	candidates := make([]gamemap.TilePos, 0, h.mapState.Width*h.mapState.Height)
	for y := 0; y < h.mapState.Height; y++ {
		for x := 0; x < h.mapState.Width; x++ {
			tile := gamemap.TilePos{X: x, Y: y}
			if !h.world.Grid().IsWalkable(tile) {
				continue
			}
			if _, inUse := occupied[tile]; inUse {
				continue
			}
			candidates = append(candidates, tile)
		}
	}

	return candidates
}

func (h *worldHub) scheduleWildRespawnLocked(now time.Time) {
	if h.maxWildPokemon <= 0 {
		return
	}
	due := now.Add(h.randomWildRespawnDelayLocked())
	h.wildRespawnDue = append(h.wildRespawnDue, due)
	sort.Slice(h.wildRespawnDue, func(i, j int) bool {
		return h.wildRespawnDue[i].Before(h.wildRespawnDue[j])
	})
}

func (h *worldHub) randomWildRespawnDelayLocked() time.Duration {
	minSeconds := int(h.wildRespawnMin / time.Second)
	maxSeconds := int(h.wildRespawnMax / time.Second)
	if minSeconds <= 0 {
		minSeconds = defaultWildRespawnMinSeconds
	}
	if maxSeconds < minSeconds {
		maxSeconds = minSeconds
	}
	if maxSeconds == minSeconds {
		return time.Duration(minSeconds) * time.Second
	}
	span := maxSeconds - minSeconds + 1
	return time.Duration(minSeconds+h.rng.Intn(span)) * time.Second
}

func (h *worldHub) processDueWildRespawns(snapshot gamemap.WorldSnapshot, now time.Time) {
	if h.maxWildPokemon <= 0 {
		return
	}
	if len(h.wildRespawnDue) == 0 {
		return
	}

	for len(h.wildRespawnDue) > 0 {
		due := h.wildRespawnDue[0]
		if due.After(now) {
			return
		}
		if len(h.wildPokemons) >= h.maxWildPokemon {
			return
		}
		if !h.spawnOneWildPokemonLocked(snapshot) {
			return
		}
		h.wildRespawnDue = h.wildRespawnDue[1:]
	}
}

func (h *worldHub) snapshotWildPokemons() []wsWildPokemon {
	if len(h.wildPokemons) == 0 {
		return nil
	}

	ids := make([]string, 0, len(h.wildPokemons))
	for id := range h.wildPokemons {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	pokemons := make([]wsWildPokemon, 0, len(ids))
	for _, id := range ids {
		pokemons = append(pokemons, h.wildPokemons[id])
	}
	return pokemons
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

// enqueuePayload creates an async send queue per client.
// 1. It decouples producers from socket writes: hub logic just enqueues; writer goroutine owns actual writes.
// 2. It prevents hub blocking on slow clients by dropping payloads when a client's queue is full.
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

		// Turning HTTP request to web socket handshake (conn is the new websocket).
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
	_ = godotenv.Load()
	cfg := loadConfig()
	ctx := context.Background()

	rdb := redis.NewClient(&redis.Options{Addr: cfg.redisAddr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("redis unavailable at startup: %v", err)
	}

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

	hubCfg := worldHubConfig{
		maxWildPokemon:    cfg.wildPokemonMaxActive,
		wildRespawnMin:    time.Duration(cfg.wildRespawnMinSeconds) * time.Second,
		wildRespawnMax:    time.Duration(cfg.wildRespawnMaxSeconds) * time.Second,
		wildSpecies:       cfg.wildPokemonSpecies,
		wildOpponentIDs:   cfg.wildPokemonOpponentIDs,
		battleStarter:     newHTTPBattleStarter(cfg.backendAPIBaseURL),
		battleInitTimeout: defaultBattleInitTimeout,
	}

	if hubCfg.maxWildPokemon > 0 {
		log.Printf(
			"wild pokemon enabled: maxActive=%d respawnRange=[%ds,%ds] species=%d opponents=%d backend=%s",
			hubCfg.maxWildPokemon,
			cfg.wildRespawnMinSeconds,
			cfg.wildRespawnMaxSeconds,
			len(hubCfg.wildSpecies),
			len(hubCfg.wildOpponentIDs),
			cfg.backendAPIBaseURL,
		)
	}

	hub := newWorldHubWithConfig(cfg.worldID, world, mapState, tickInterval, hubCfg)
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

	mux.HandleFunc("/ws", makeWSHandler(hub))

	addr := fmt.Sprintf(":%d", cfg.port)
	log.Printf("world-server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
