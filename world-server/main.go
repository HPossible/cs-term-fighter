package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	defaultWildPokemonMaxActive   = 10
	minimumWildPokemonActive      = 10
	defaultWildRespawnMinSeconds  = 45
	defaultWildRespawnMaxSeconds  = 120
	defaultWildLifetimeMinSeconds = 60
	defaultWildLifetimeMaxSeconds = 120
	defaultWorldPort              = 8080
	defaultWorldWidth             = 100
	defaultWorldHeight            = 100
	defaultWorldTickMS            = 120
	defaultRedisAddr              = "localhost:6379"
	defaultWorldID                = "world-1"
	defaultWorldMapFile           = "assets/map.txt"
)

// Configuration Reading
type config struct {
	port                   int
	redisURL               string
	redisAddr              string
	worldID                string
	width                  int
	height                 int
	tickMS                 int
	mapFile                string
	battleAPIBaseURL       string
	wildPokemonMaxActive   int
	wildRespawnMinSeconds  int
	wildRespawnMaxSeconds  int
	wildLifetimeMinSeconds int
	wildLifetimeMaxSeconds int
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

func speciesFromEncounterTemplates(templates []gamemap.EncounterTemplate) []string {
	if len(templates) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(templates))
	species := make([]string, 0, len(templates))
	for _, template := range templates {
		name := strings.TrimSpace(template.Name)
		if name == "" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		species = append(species, name)
	}
	return species
}

func loadConfig() config {
	return config{
		port:                   mustAtoi(getEnv("PORT", strconv.Itoa(defaultWorldPort)), defaultWorldPort),
		redisURL:               strings.TrimSpace(getEnv("REDIS_URL", "")),
		redisAddr:              getEnv("REDIS_ADDR", defaultRedisAddr),
		worldID:                getEnv("WORLD_ID", defaultWorldID),
		width:                  mustAtoi(getEnv("WORLD_WIDTH", strconv.Itoa(defaultWorldWidth)), defaultWorldWidth),
		height:                 mustAtoi(getEnv("WORLD_HEIGHT", strconv.Itoa(defaultWorldHeight)), defaultWorldHeight),
		tickMS:                 mustAtoi(getEnv("WORLD_TICK_MS", strconv.Itoa(defaultWorldTickMS)), defaultWorldTickMS),
		mapFile:                strings.TrimSpace(getEnv("WORLD_MAP_FILE", defaultWorldMapFile)),
		battleAPIBaseURL:       strings.TrimSpace(getEnv("BATTLE_API_BASE_URL", defaultBattleAPIBaseURL)),
		wildPokemonMaxActive:   mustAtoi(getEnv("WILD_POKEMON_MAX_ACTIVE", strconv.Itoa(defaultWildPokemonMaxActive)), defaultWildPokemonMaxActive),
		wildRespawnMinSeconds:  mustAtoi(getEnv("WILD_POKEMON_RESPAWN_MIN_SEC", strconv.Itoa(defaultWildRespawnMinSeconds)), defaultWildRespawnMinSeconds),
		wildRespawnMaxSeconds:  mustAtoi(getEnv("WILD_POKEMON_RESPAWN_MAX_SEC", strconv.Itoa(defaultWildRespawnMaxSeconds)), defaultWildRespawnMaxSeconds),
		wildLifetimeMinSeconds: mustAtoi(getEnv("WILD_POKEMON_LIFETIME_MIN_SEC", strconv.Itoa(defaultWildLifetimeMinSeconds)), defaultWildLifetimeMinSeconds),
		wildLifetimeMaxSeconds: mustAtoi(getEnv("WILD_POKEMON_LIFETIME_MAX_SEC", strconv.Itoa(defaultWildLifetimeMaxSeconds)), defaultWildLifetimeMaxSeconds),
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
	Type            string          `json:"type"`
	Input           *wsInputPayload `json:"input,omitempty"`
	TargetPlayerID  string          `json:"targetPlayerId,omitempty"`
	SelectedTermIDs []string        `json:"selectedTermIds,omitempty"`
	EncounterID     string          `json:"encounterId,omitempty"`
	InviteID        string          `json:"inviteId,omitempty"`
	Accept          *bool           `json:"accept,omitempty"`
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
	Level   int             `json:"level"`
	Tile    gamemap.TilePos `json:"tile"`
}

type wsServerMessage struct {
	Type         string                 `json:"type"`
	Error        string                 `json:"error,omitempty"`
	WorldID      string                 `json:"worldId,omitempty"`
	PlayerID     string                 `json:"playerId,omitempty"`
	Map          *wsMapState            `json:"map,omitempty"`
	Player       *gamemap.PlayerState   `json:"player,omitempty"`
	Pokemons     []wsWildPokemon        `json:"pokemons,omitempty"`
	Snapshot     *gamemap.WorldSnapshot `json:"snapshot,omitempty"`
	Tick         uint64                 `json:"tick,omitempty"`
	InviteID     string                 `json:"inviteId,omitempty"`
	FromPlayerID string                 `json:"fromPlayerId,omitempty"`
	ToPlayerID   string                 `json:"toPlayerId,omitempty"`
	ByPlayerID   string                 `json:"byPlayerId,omitempty"`
	ExpiresAt    string                 `json:"expiresAt,omitempty"`
	BattleID     string                 `json:"battleId,omitempty"`
	PlayerAID    string                 `json:"playerAId,omitempty"`
	PlayerBID    string                 `json:"playerBId,omitempty"`
	Reason       string                 `json:"reason,omitempty"`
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

type wildBattleStartedCommand struct {
	client      *wsClient
	encounterID string
}

type worldHubConfig struct {
	maxWildPokemon  int
	wildRespawnMin  time.Duration
	wildRespawnMax  time.Duration
	wildLifetimeMin time.Duration
	wildLifetimeMax time.Duration
	wildSpecies     []string
	rng             *rand.Rand
	now             func() time.Time
	battleCreator   battleCreator
}

func (c worldHubConfig) normalize() worldHubConfig {
	if c.maxWildPokemon < 0 {
		c.maxWildPokemon = 0
	}
	if c.maxWildPokemon > 0 && c.maxWildPokemon < minimumWildPokemonActive {
		c.maxWildPokemon = minimumWildPokemonActive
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
	if c.wildLifetimeMin <= 0 {
		c.wildLifetimeMin = time.Duration(defaultWildLifetimeMinSeconds) * time.Second
	}
	if c.wildLifetimeMax <= 0 {
		c.wildLifetimeMax = time.Duration(defaultWildLifetimeMaxSeconds) * time.Second
	}
	if c.wildLifetimeMax < c.wildLifetimeMin {
		c.wildLifetimeMax = c.wildLifetimeMin
	}

	if len(c.wildSpecies) > 0 {
		c.wildSpecies = parseCSV(strings.Join(c.wildSpecies, ","))
	}

	if c.rng == nil {
		c.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	if c.now == nil {
		c.now = time.Now
	}

	return c
}

type worldHub struct {
	worldID      string
	world        *gamemap.AuthoritativeWorld
	mapState     *wsMapState
	tickInterval time.Duration

	register           chan registerCommand
	unregister         chan unregisterCommand
	setInput           chan inputCommand
	disconnect         chan disconnectCommand
	battleInvite       chan battleInviteRequestCommand
	battleInviteAnswer chan battleInviteResponseCommand
	battleCreated      chan battleInviteCreatedCommand
	wildBattleStarted  chan wildBattleStartedCommand

	clients        map[*wsClient]struct{}
	playerToClient map[string]*wsClient

	maxWildPokemon     int
	wildRespawnMin     time.Duration
	wildRespawnMax     time.Duration
	wildLifetimeMin    time.Duration
	wildLifetimeMax    time.Duration
	wildSpecies        []string
	now                func() time.Time
	rng                *rand.Rand
	wildPokemons       map[string]wsWildPokemon
	wildPokemonExpires map[string]time.Time
	wildRespawnDue     []time.Time
	invites            map[string]battleInvite
	pendingInvite      map[string]string
	battleCreator      battleCreator
}

func newWorldHub(worldID string, world *gamemap.AuthoritativeWorld, mapState *wsMapState, tickInterval time.Duration) *worldHub {
	return newWorldHubWithConfig(worldID, world, mapState, tickInterval, worldHubConfig{})
}

func newWorldHubWithConfig(worldID string, world *gamemap.AuthoritativeWorld, mapState *wsMapState, tickInterval time.Duration, cfg worldHubConfig) *worldHub {
	cfg = cfg.normalize()
	wildSpecies := append([]string(nil), cfg.wildSpecies...)
	if len(wildSpecies) == 0 {
		wildSpecies = speciesFromEncounterTemplates(world.EncounterTemplates())
	}

	h := &worldHub{
		worldID:            worldID,
		world:              world,
		mapState:           mapState,
		tickInterval:       tickInterval,
		register:           make(chan registerCommand, 256),
		unregister:         make(chan unregisterCommand, 256),
		setInput:           make(chan inputCommand, 4096),
		disconnect:         make(chan disconnectCommand, 1024),
		battleInvite:       make(chan battleInviteRequestCommand, 256),
		battleInviteAnswer: make(chan battleInviteResponseCommand, 256),
		battleCreated:      make(chan battleInviteCreatedCommand, 256),
		wildBattleStarted:  make(chan wildBattleStartedCommand, 256),
		clients:            make(map[*wsClient]struct{}),
		playerToClient:     make(map[string]*wsClient),
		maxWildPokemon:     cfg.maxWildPokemon,
		wildRespawnMin:     cfg.wildRespawnMin,
		wildRespawnMax:     cfg.wildRespawnMax,
		wildLifetimeMin:    cfg.wildLifetimeMin,
		wildLifetimeMax:    cfg.wildLifetimeMax,
		wildSpecies:        wildSpecies,
		now:                cfg.now,
		rng:                cfg.rng,
		wildPokemons:       make(map[string]wsWildPokemon),
		wildPokemonExpires: make(map[string]time.Time),
		wildRespawnDue:     make([]time.Time, 0),
		invites:            make(map[string]battleInvite),
		pendingInvite:      make(map[string]string),
		battleCreator:      cfg.battleCreator,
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
			h.cancelInvitesForPlayer(playerID, "player disconnected")
			h.world.DisconnectPlayer(playerID)
			delete(h.playerToClient, playerID)
			cmd.client.playerID = ""
			h.sendToClient(cmd.client, wsServerMessage{
				Type:    "player_disconnected",
				WorldID: h.worldID,
			})
		case cmd := <-h.battleInvite:
			h.handleBattleInviteRequest(cmd)
		case cmd := <-h.battleInviteAnswer:
			h.handleBattleInviteResponse(cmd)
		case cmd := <-h.battleCreated:
			h.handleBattleInviteCreated(cmd)
		case cmd := <-h.wildBattleStarted:
			h.handleWildBattleStarted(cmd)
		case <-ticker.C:
			res := h.tickWorldLocked()
			now := h.now().UTC()
			h.expirePendingInvites(now)

			h.expireWildPokemonsLocked(now)
			h.handleWildPokemonEncounters(res.Updates, now)
			h.processDueWildRespawns(res.Snapshot, now)
			h.ensureMinimumWildPokemonLocked(res.Snapshot)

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
		if _, occupiedByPokemon := h.findWildPokemonByTile(*cmd.tile); occupiedByPokemon {
			err = errors.New("world: spawn tile occupied by pokemon")
		} else {
			state, err = h.world.AddPlayerAtTile(playerID, *cmd.tile)
		}
	} else {
		spawn, spawnErr := h.randomPlayerSpawnTileLocked(h.world.Snapshot())
		if spawnErr != nil {
			err = spawnErr
		} else {
			state, err = h.world.AddPlayerAtTile(playerID, spawn)
		}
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

func (h *worldHub) tickWorldLocked() gamemap.TickResult {
	blockedInputs := h.suppressInputsIntoWildPokemonTilesLocked()
	res := h.world.Tick(h.tickInterval.Seconds())
	h.restoreSuppressedInputsLocked(blockedInputs)
	return res
}

func (h *worldHub) suppressInputsIntoWildPokemonTilesLocked() map[string]gamemap.InputMask {
	if len(h.wildPokemons) == 0 {
		return nil
	}

	blockedTiles := make(map[gamemap.TilePos]struct{}, len(h.wildPokemons))
	for _, pokemon := range h.wildPokemons {
		blockedTiles[pokemon.Tile] = struct{}{}
	}

	snapshot := h.world.Snapshot()
	suppressed := make(map[string]gamemap.InputMask)
	for _, player := range snapshot.Players {
		if player.Input == 0 {
			continue
		}

		nextTile, moved, _ := h.world.Grid().MoveTile(player.Tile, player.Input)
		if !moved {
			continue
		}
		if _, blocked := blockedTiles[nextTile]; !blocked {
			continue
		}
		if err := h.world.SetPlayerInput(player.ID, 0); err != nil {
			log.Printf("world: suppress input into pokemon tile failed for %s: %v", player.ID, err)
			continue
		}
		suppressed[player.ID] = player.Input
	}

	if len(suppressed) == 0 {
		return nil
	}
	return suppressed
}

func (h *worldHub) restoreSuppressedInputsLocked(suppressed map[string]gamemap.InputMask) {
	for playerID, input := range suppressed {
		if err := h.world.SetPlayerInput(playerID, input); err != nil {
			log.Printf("world: restore suppressed input failed for %s: %v", playerID, err)
		}
	}
}

func (h *worldHub) removeClient(c *wsClient) {
	if _, ok := h.clients[c]; !ok {
		return
	}
	delete(h.clients, c)
	if c.playerID != "" {
		h.cancelInvitesForPlayer(c.playerID, "player disconnected")
		h.world.DisconnectPlayer(c.playerID)
		delete(h.playerToClient, c.playerID)
		c.playerID = ""
	}
	close(c.send)
}

func (h *worldHub) handleWildPokemonEncounters(updates []gamemap.PlayerTickUpdate, now time.Time) {
	if len(h.wildPokemons) == 0 {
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

		h.removeWildPokemonLocked(pokemon.ID, now)

		log.Printf(
			"wild pokemon captured: player=%s pokemon=%s pokemonId=%s",
			update.ID,
			pokemon.Species,
			pokemon.ID,
		)
	}
}

func (h *worldHub) handleWildBattleStarted(cmd wildBattleStartedCommand) {
	encounterID := strings.TrimSpace(cmd.encounterID)
	if encounterID == "" {
		h.sendToClient(cmd.client, wsServerMessage{
			Type:  "error",
			Error: "world: missing encounterId for wild battle start",
		})
		return
	}

	now := h.now().UTC()
	if _, removed := h.removeWildPokemonLocked(encounterID, now); !removed {
		return
	}
	h.ensureMinimumWildPokemonLocked(h.world.Snapshot())
}

func (h *worldHub) removeWildPokemonLocked(pokemonID string, now time.Time) (wsWildPokemon, bool) {
	pokemon, ok := h.wildPokemons[pokemonID]
	if !ok {
		return wsWildPokemon{}, false
	}
	delete(h.wildPokemons, pokemonID)
	delete(h.wildPokemonExpires, pokemonID)
	h.scheduleWildRespawnLocked(now)
	return pokemon, true
}

func (h *worldHub) expireWildPokemonsLocked(now time.Time) {
	if len(h.wildPokemonExpires) == 0 {
		return
	}
	for pokemonID, expiresAt := range h.wildPokemonExpires {
		if expiresAt.After(now) {
			continue
		}
		h.removeWildPokemonLocked(pokemonID, now)
	}
}

func (h *worldHub) findWildPokemonByTile(tile gamemap.TilePos) (wsWildPokemon, bool) {
	for _, pokemon := range h.wildPokemons {
		if pokemon.Tile == tile {
			return pokemon, true
		}
	}
	return wsWildPokemon{}, false
}

func (h *worldHub) randomPlayerSpawnTileLocked(snapshot gamemap.WorldSnapshot) (gamemap.TilePos, error) {
	candidates := h.availableWildSpawnTiles(snapshot)
	if len(candidates) == 0 {
		return gamemap.TilePos{}, errors.New("world: no walkable spawn tile found")
	}
	return candidates[h.rng.Intn(len(candidates))], nil
}

func (h *worldHub) fillWildPokemonToCapLocked(snapshot gamemap.WorldSnapshot) {
	for len(h.wildPokemons) < h.maxWildPokemon {
		if !h.spawnOneWildPokemonLocked(snapshot) {
			return
		}
	}
}

func (h *worldHub) ensureMinimumWildPokemonLocked(snapshot gamemap.WorldSnapshot) {
	if h.maxWildPokemon <= 0 {
		return
	}
	target := minimumWildPokemonActive
	if h.maxWildPokemon < target {
		target = h.maxWildPokemon
	}
	for len(h.wildPokemons) < target {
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
		Level:   h.rng.Intn(4) + 1,
		Tile:    tile,
	}
	h.wildPokemonExpires[pokemonID] = h.now().UTC().Add(h.randomWildLifetimeLocked())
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

func (h *worldHub) randomWildLifetimeLocked() time.Duration {
	minSeconds := int(h.wildLifetimeMin / time.Second)
	maxSeconds := int(h.wildLifetimeMax / time.Second)
	if minSeconds <= 0 {
		minSeconds = defaultWildLifetimeMinSeconds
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
		h.wildRespawnDue = h.wildRespawnDue[1:]
		if len(h.wildPokemons) >= h.maxWildPokemon {
			continue
		}
		if !h.spawnOneWildPokemonLocked(snapshot) {
			return
		}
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
			case "battle_invite_request":
				hub.battleInvite <- battleInviteRequestCommand{
					client:          client,
					targetPlayerID:  msg.TargetPlayerID,
					selectedTermIDs: msg.SelectedTermIDs,
				}
			case "battle_invite_response":
				if msg.Accept == nil {
					sendDirect(client, wsServerMessage{
						Type:  "error",
						Error: "world: missing accept flag for battle invite response",
					})
					continue
				}
				hub.battleInviteAnswer <- battleInviteResponseCommand{
					client:          client,
					inviteID:        msg.InviteID,
					accept:          *msg.Accept,
					selectedTermIDs: msg.SelectedTermIDs,
				}
			case "wild_battle_started":
				hub.wildBattleStarted <- wildBattleStartedCommand{
					client:      client,
					encounterID: msg.EncounterID,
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

	var rdb *redis.Client
	if cfg.redisURL != "" {
		redisOptions, err := redis.ParseURL(cfg.redisURL)
		if err != nil {
			log.Printf("invalid REDIS_URL, falling back to REDIS_ADDR: %v", err)
		} else {
			rdb = redis.NewClient(redisOptions)
		}
	}
	if rdb == nil {
		rdb = redis.NewClient(&redis.Options{Addr: cfg.redisAddr})
	}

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

	fallbackWildSpecies := speciesFromEncounterTemplates(world.EncounterTemplates())
	envWildSpecies := parseCSV(getEnv("WILD_SPECIES", ""))
	catalogCtx, cancelCatalogFetch := context.WithTimeout(ctx, wildCatalogFetchTimeout)
	defer cancelCatalogFetch()
	resolvedWildSpecies, wildSpeciesSource, wildSpeciesErr := resolveWildSpeciesForStartup(
		catalogCtx,
		envWildSpecies,
		newHTTPWildCatalogClient(cfg.battleAPIBaseURL),
		fallbackWildSpecies,
	)
	if wildSpeciesErr != nil {
		log.Printf("wild species bootstrap warning: %v", wildSpeciesErr)
	}
	log.Printf("wild species source: %s (count=%d)", wildSpeciesSource, len(resolvedWildSpecies))

	hubCfg := worldHubConfig{
		maxWildPokemon:  cfg.wildPokemonMaxActive,
		wildRespawnMin:  time.Duration(cfg.wildRespawnMinSeconds) * time.Second,
		wildRespawnMax:  time.Duration(cfg.wildRespawnMaxSeconds) * time.Second,
		wildLifetimeMin: time.Duration(cfg.wildLifetimeMinSeconds) * time.Second,
		wildLifetimeMax: time.Duration(cfg.wildLifetimeMaxSeconds) * time.Second,
		wildSpecies:     resolvedWildSpecies,
		battleCreator:   newHTTPBattleCreator(cfg.battleAPIBaseURL),
	}

	if hubCfg.maxWildPokemon > 0 {
		log.Printf(
			"wild pokemon enabled: maxActive=%d minActive=%d respawnRange=[%ds,%ds] lifetimeRange=[%ds,%ds]",
			hubCfg.maxWildPokemon,
			minimumWildPokemonActive,
			cfg.wildRespawnMinSeconds,
			cfg.wildRespawnMaxSeconds,
			cfg.wildLifetimeMinSeconds,
			cfg.wildLifetimeMaxSeconds,
		)
	}
	log.Printf("battle invite backend API base: %s", cfg.battleAPIBaseURL)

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
