package gamemap

import (
	"container/heap"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"sort"
	"time"
)

// PlayerState is one authoritative runtime player state.
type PlayerState struct {
	ID                string
	Tile              TilePos
	Input             InputMask
	LastHitTerrain    bool
	LastBlockedByPeer bool
	LastEnteredTile   bool
	LastTick          uint64
}

// TileOccupancy is a snapshot-friendly occupancy record.
type TileOccupancy struct {
	Tile      TilePos
	PlayerIDs []string
}

// WorldSnapshot is a read-only view of dynamic runtime state.
type WorldSnapshot struct {
	Tick      uint64
	UpdatedAt time.Time
	Players   []PlayerState
	Occupancy []TileOccupancy
}

// DynamicStepFn advances one player on the stationary map for a single tick.
type DynamicStepFn func(fromTile TilePos, input InputMask, dt float64) (toTile TilePos, moved bool, hit bool)

type dynamicPlayer struct {
	ID                string
	Tile              TilePos
	Input             InputMask
	LastHitTerrain    bool
	LastBlockedByPeer bool
	LastEnteredTile   bool
	LastTick          uint64
}

type tickCandidate struct {
	update PlayerTickUpdate
}

// WildPokemon is one active encounter entity placed on the world grid.
type WildPokemon struct {
	ID      string
	Species string
	Tile    TilePos
}

// WildEncounter records a collision between a player and a wild pokemon.
type WildEncounter struct {
	PlayerID string
	Pokemon  WildPokemon
}

type wildRespawnHeap []time.Duration

func (h wildRespawnHeap) Len() int            { return len(h) }
func (h wildRespawnHeap) Less(i, j int) bool  { return h[i] < h[j] }
func (h wildRespawnHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *wildRespawnHeap) Push(x interface{}) { *h = append(*h, x.(time.Duration)) }
func (h *wildRespawnHeap) Pop() interface{} {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// DynamicMap owns runtime (non-persistent) world state.
type DynamicMap struct {
	players        map[string]*dynamicPlayer
	occupancy      map[TilePos]string
	encounters     []EncounterTemplate
	wildPokemons   map[string]WildPokemon // Tracks all current pokemons on map
	wildByTile     map[TilePos]string     // Allows O(1) lookup for pokemon occupancy by tile
	wildSpecies    []string
	maxWildPokemon int
	wildRespawnMin time.Duration
	wildRespawnMax time.Duration
	wildRespawnAt  wildRespawnHeap
	wildSeq        uint64
	rng            *rand.Rand
	elapsed        time.Duration
	tick           uint64
	updatedAt      time.Time
}

func NewDynamicMap(now time.Time) *DynamicMap {
	if now.IsZero() {
		now = time.Now()
	}
	encounters, species := loadDefaultEncountersAndSpecies()
	return &DynamicMap{
		players:      make(map[string]*dynamicPlayer),
		occupancy:    make(map[TilePos]string),
		encounters:   encounters,
		wildPokemons: make(map[string]WildPokemon),
		wildByTile:   make(map[TilePos]string),
		wildSpecies:  species,
		rng:          rand.New(rand.NewSource(time.Now().UnixNano())),
		updatedAt:    now,
	}
}

func (m *DynamicMap) TickCount() uint64 {
	return m.tick
}

func (m *DynamicMap) AddPlayer(id string, spawn TilePos) (PlayerState, error) {
	var zero PlayerState
	if id == "" {
		return zero, errors.New("world: empty player id")
	}
	if _, exists := m.players[id]; exists {
		return zero, errors.New("world: player already exists")
	}
	if _, occupied := m.occupancy[spawn]; occupied {
		return zero, errors.New("world: tile already occupied")
	}

	p := &dynamicPlayer{
		ID:       id,
		Tile:     spawn,
		LastTick: m.tick,
	}

	m.players[id] = p
	m.occupancy[spawn] = id
	m.updatedAt = time.Now()
	return m.playerState(p), nil
}

func (m *DynamicMap) RemovePlayer(id string) bool {
	p, ok := m.players[id]
	if !ok {
		return false
	}

	delete(m.players, id)
	delete(m.occupancy, p.Tile)
	m.updatedAt = time.Now()
	return true
}

func (m *DynamicMap) SetPlayerInput(id string, input InputMask) error {
	p, ok := m.players[id]
	if !ok {
		return errors.New("world: player not found")
	}
	p.Input = input
	m.updatedAt = time.Now()
	return nil
}

func (m *DynamicMap) GetPlayer(id string) (PlayerState, bool) {
	p, ok := m.players[id]
	if !ok {
		return PlayerState{}, false
	}
	return m.playerState(p), true
}

func (m *DynamicMap) Snapshot() WorldSnapshot {
	return m.snapshot()
}

// Encounters returns a copy of encounter templates loaded into runtime state.
func (m *DynamicMap) Encounters() []EncounterTemplate {
	if len(m.encounters) == 0 {
		return nil
	}

	out := make([]EncounterTemplate, 0, len(m.encounters))
	for _, encounter := range m.encounters {
		cloned := encounter
		cloned.Moves = append([]string(nil), encounter.Moves...)
		out = append(out, cloned)
	}
	return out
}

// ConfigureWildPokemons sets active wild-pokemon runtime behavior.
func (m *DynamicMap) ConfigureWildPokemons(maxActive int, respawnMin, respawnMax time.Duration, rng *rand.Rand) {
	if maxActive < 0 {
		maxActive = 0
	}
	if respawnMin < 0 {
		respawnMin = 0
	}
	if respawnMax < respawnMin {
		respawnMax = respawnMin
	}
	if rng != nil {
		m.rng = rng
	} else if m.rng == nil {
		m.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	m.maxWildPokemon = maxActive
	m.wildRespawnMin = respawnMin
	m.wildRespawnMax = respawnMax

	if m.maxWildPokemon == 0 {
		m.wildPokemons = make(map[string]WildPokemon)
		m.wildByTile = make(map[TilePos]string)
		m.wildRespawnAt = nil
	}
}

// wildPokemonsSnapshot returns active wild pokemons sorted by ID.
// This is then collected by the world tick function to return TickResult
func (m *DynamicMap) wildPokemonsSnapshot() []WildPokemon {
	if len(m.wildPokemons) == 0 {
		return nil
	}

	ids := make([]string, 0, len(m.wildPokemons))
	for id := range m.wildPokemons {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	pokemons := make([]WildPokemon, 0, len(ids))
	for _, id := range ids {
		pokemons = append(pokemons, m.wildPokemons[id])
	}
	return pokemons
}

// ProcessWildPokemons resolves collisions and performs delayed wild-pokemon respawns.
func (m *DynamicMap) ProcessWildPokemons(updates []PlayerTickUpdate, walkableTiles []TilePos) []WildEncounter {
	encounters := m.captureWildPokemonCollisions(updates)
	m.scheduleWildRespawns(len(encounters))
	m.respawnDueWildPokemons(walkableTiles)
	return encounters
}

func (m *DynamicMap) Tick(dt float64, step DynamicStepFn) (tick uint64, updatedAt time.Time, updates []PlayerTickUpdate, snapshot WorldSnapshot) {
	ids := m.sortedPlayerIDs()
	candidates := make(map[string]tickCandidate, len(ids))

	for _, id := range ids {
		p := m.players[id]
		prevTile := p.Tile
		nextTile, moved, hitTerrain := step(prevTile, p.Input, dt)

		update := PlayerTickUpdate{
			ID:             id,
			PrevTile:       prevTile,
			Tile:           nextTile,
			Input:          p.Input,
			HitTerrain:     hitTerrain,
			EnteredNewTile: moved,
		}
		candidates[id] = tickCandidate{update: update}
	}

	updates = make([]PlayerTickUpdate, 0, len(ids))
	occupied := make(map[TilePos]string, len(m.occupancy))
	for tile, id := range m.occupancy {
		occupied[tile] = id
	}

	for _, id := range ids {
		c := candidates[id]
		p := m.players[id]
		prevTile := c.update.PrevTile
		nextTile := c.update.Tile
		enteredNewTile := c.update.EnteredNewTile
		blockedByPlayer := false

		if enteredNewTile {
			if occupantID, occupiedByPeer := occupied[nextTile]; occupiedByPeer && occupantID != id {
				nextTile = prevTile
				enteredNewTile = false
				blockedByPlayer = true
			} else {
				delete(occupied, prevTile)
				occupied[nextTile] = id
			}
		}

		p.Tile = nextTile
		p.LastHitTerrain = c.update.HitTerrain
		p.LastBlockedByPeer = blockedByPlayer
		p.LastEnteredTile = enteredNewTile

		c.update.Tile = nextTile
		c.update.EnteredNewTile = enteredNewTile
		c.update.BlockedByPlayer = blockedByPlayer

		updates = append(updates, c.update)
	}

	m.tick++
	if dt > 0 {
		m.elapsed += time.Duration(dt * float64(time.Second))
	}
	now := time.Now()
	m.updatedAt = now
	for _, id := range ids {
		m.players[id].LastTick = m.tick
	}
	m.occupancy = occupied

	snapshot = m.snapshot()
	return m.tick, now, updates, snapshot
}

// Called in each tick iteration
// Loop through all playerTickUpdate and see if the new updated position of player collide with a pokemon
func (m *DynamicMap) captureWildPokemonCollisions(updates []PlayerTickUpdate) []WildEncounter {
	if len(m.wildPokemons) == 0 {
		return nil
	}

	encounters := make([]WildEncounter, 0, len(updates))
	for _, update := range updates {
		if !update.EnteredNewTile {
			continue
		}

		pokemonID, ok := m.wildByTile[update.Tile]
		if !ok {
			continue
		}

		pokemon := m.wildPokemons[pokemonID]
		delete(m.wildPokemons, pokemonID)
		delete(m.wildByTile, update.Tile)
		encounters = append(encounters, WildEncounter{
			PlayerID: update.ID,
			Pokemon:  pokemon,
		})
	}

	return encounters
}

// Initial Wild Pokemons Spawn called when world is initialized.
func (m *DynamicMap) seedInitialWildPokemons(walkableTiles []TilePos) {
	if m.maxWildPokemon <= 0 {
		log.Printf("world: seedInitialWildPokemons invalid maxWildPokemon=%d (must be > 0)", m.maxWildPokemon)
		return
	}
	if len(m.wildPokemons) != 0 {
		log.Printf("world: seedInitialWildPokemons expected 0 active wild pokemon at game start, found=%d", len(m.wildPokemons))
		return
	}
	m.spawnWildPokemons(m.maxWildPokemon, walkableTiles)
}

func (m *DynamicMap) scheduleWildRespawns(count int) {
	if count <= 0 || m.maxWildPokemon <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		delay := m.wildRespawnMin
		if m.wildRespawnMax > m.wildRespawnMin {
			window := m.wildRespawnMax - m.wildRespawnMin
			delay += time.Duration(m.rng.Int63n(int64(window) + 1))
		}
		heap.Push(&m.wildRespawnAt, m.elapsed+delay)
	}
}

func (m *DynamicMap) respawnDueWildPokemons(walkableTiles []TilePos) {
	for len(m.wildRespawnAt) > 0 && m.wildRespawnAt[0] <= m.elapsed {
		heap.Pop(&m.wildRespawnAt)
		// If pokemon limit reached, just skip 
		if len(m.wildPokemons) >= m.maxWildPokemon {
			continue
		}
		// Add the spawn plan back to schedule if spawn at curent moment fails
		if m.spawnWildPokemons(1, walkableTiles) == 0 {
			heap.Push(&m.wildRespawnAt, m.elapsed+time.Nanosecond)
		}
	}
}

// Current implementation spawn random species
func (m *DynamicMap) spawnWildPokemons(count int, walkableTiles []TilePos) int {
	if count <= 0 || m.maxWildPokemon <= 0 || len(m.wildSpecies) == 0 || len(walkableTiles) == 0 {
		return 0
	}
	candidates := m.availableWildSpawnTiles(walkableTiles)
	spawned := 0
	for spawned < count && len(m.wildPokemons) < m.maxWildPokemon && len(candidates) > 0 {
		tileIndex := m.rng.Intn(len(candidates))
		tile := candidates[tileIndex]
		// swap-remove to keep remaining candidates unique
		candidates[tileIndex] = candidates[len(candidates)-1]
		candidates = candidates[:len(candidates)-1]

		species := m.wildSpecies[m.rng.Intn(len(m.wildSpecies))]
		m.wildSeq++
		pokemonID := fmt.Sprintf("wild-%d", m.wildSeq)
		pokemon := WildPokemon{
			ID:      pokemonID,
			Species: species,
			Tile:    tile,
		}

		m.wildPokemons[pokemonID] = pokemon
		m.wildByTile[tile] = pokemonID
		spawned++
	}
	return spawned
}

// Collect all position available for spawning pokemon
func (m *DynamicMap) availableWildSpawnTiles(walkableTiles []TilePos) []TilePos {
	candidates := make([]TilePos, 0, len(walkableTiles))
	for _, tile := range walkableTiles {
		if _, occupied := m.occupancy[tile]; occupied {
			continue
		}
		if _, hasPokemon := m.wildByTile[tile]; hasPokemon {
			continue
		}
		candidates = append(candidates, tile)
	}
	return candidates
}

func (m *DynamicMap) snapshot() WorldSnapshot {
	players := make([]PlayerState, 0, len(m.players))
	for _, id := range m.sortedPlayerIDs() {
		players = append(players, m.playerState(m.players[id]))
	}

	tiles := make([]TilePos, 0, len(m.occupancy))
	for tile := range m.occupancy {
		tiles = append(tiles, tile)
	}
	sort.Slice(tiles, func(i, j int) bool {
		if tiles[i].Y != tiles[j].Y {
			return tiles[i].Y < tiles[j].Y
		}
		return tiles[i].X < tiles[j].X
	})

	occupancy := make([]TileOccupancy, 0, len(tiles))
	for _, tile := range tiles {
		occupancy = append(occupancy, TileOccupancy{
			Tile:      tile,
			PlayerIDs: []string{m.occupancy[tile]},
		})
	}

	return WorldSnapshot{
		Tick:      m.tick,
		UpdatedAt: m.updatedAt,
		Players:   players,
		Occupancy: occupancy,
	}
}

func (m *DynamicMap) playerState(p *dynamicPlayer) PlayerState {
	return PlayerState{
		ID:                p.ID,
		Tile:              p.Tile,
		Input:             p.Input,
		LastHitTerrain:    p.LastHitTerrain,
		LastBlockedByPeer: p.LastBlockedByPeer,
		LastEnteredTile:   p.LastEnteredTile,
		LastTick:          p.LastTick,
	}
}

func (m *DynamicMap) sortedPlayerIDs() []string {
	ids := make([]string, 0, len(m.players))
	for id := range m.players {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
