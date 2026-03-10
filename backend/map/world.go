package gamemap

import (
	"context"
	"errors"
	"math/rand"
	"sync"
	"time"
)

// AuthoritativeWorldConfig configures server-side simulation.
// The runtime is fully tile-based, so config is intentionally minimal.
type AuthoritativeWorldConfig struct {
	WildPokemonMaxActive  int
	WildPokemonRespawnMin time.Duration
	WildPokemonRespawnMax time.Duration
	WildPokemonRNG        *rand.Rand
}

func (c AuthoritativeWorldConfig) normalize(m *StationaryMap) (AuthoritativeWorldConfig, error) {
	if m == nil || m.W <= 0 || m.H <= 0 {
		return c, errors.New("world: nil map")
	}
	if c.WildPokemonMaxActive < 0 {
		return c, errors.New("world: WildPokemonMaxActive must be >= 0")
	}
	if c.WildPokemonRespawnMin < 0 {
		return c, errors.New("world: WildPokemonRespawnMin must be >= 0")
	}
	if c.WildPokemonRespawnMax < c.WildPokemonRespawnMin {
		return c, errors.New("world: WildPokemonRespawnMax must be >= WildPokemonRespawnMin")
	}
	return c, nil
}

// PlayerTickUpdate records one player's simulation result for a tick.
type PlayerTickUpdate struct {
	ID              string
	PrevTile        TilePos
	Tile            TilePos
	Input           InputMask
	HitTerrain      bool
	BlockedByPlayer bool
	EnteredNewTile  bool
}

// TickResult contains the authoritative state transition for a single tick.
type TickResult struct {
	Tick           uint64
	DT             float64
	UpdatedAt      time.Time
	Updates        []PlayerTickUpdate
	Snapshot       WorldSnapshot
	WildEncounters []WildEncounter
	WildPokemons   []WildPokemon
}

// AuthoritativeWorld composes persistent terrain (StationaryMap) with runtime state (DynamicMap).
type AuthoritativeWorld struct {
	mu         sync.RWMutex
	stationary *StationaryMap
	dynamic    *DynamicMap
	rng        *rand.Rand
}

// NewAuthoritativeWorld constructs a world in one call by creating
// a StationaryMap internally.
func NewAuthoritativeWorld(name string, width, height int, tileSize float64, defaultWalkable bool, cfg AuthoritativeWorldConfig) (*AuthoritativeWorld, error) {
	sm, err := NewStationaryMapFromDimensions(name, width, height, tileSize, defaultWalkable)
	if err != nil {
		return nil, err
	}

	return NewAuthoritativeWorldFromStationaryMap(sm, cfg)
}

// NewAuthoritativeWorldFromStationaryMap constructs a world around an existing stationary map.
func NewAuthoritativeWorldFromStationaryMap(sm *StationaryMap, cfg AuthoritativeWorldConfig) (*AuthoritativeWorld, error) {
	cfg, err := cfg.normalize(sm)
	if err != nil {
		return nil, err
	}

	world := &AuthoritativeWorld{
		stationary: sm,
		dynamic:    NewDynamicMap(time.Now()),
		rng:        rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	world.dynamic.ConfigureWildPokemons(
		cfg.WildPokemonMaxActive,
		cfg.WildPokemonRespawnMin,
		cfg.WildPokemonRespawnMax,
		cfg.WildPokemonRNG,
	)
	world.dynamic.seedInitialWildPokemons(world.stationary.WalkableTiles())
	return world, nil
}

func (w *AuthoritativeWorld) StationaryMap() *StationaryMap {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.stationary
}

func (w *AuthoritativeWorld) Grid() *StationaryMap {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.stationary
}

func (w *AuthoritativeWorld) TickCount() uint64 {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.dynamic.TickCount()
}

// ConnectPlayer inserts a newly connected player at a random free walkable tile.
func (w *AuthoritativeWorld) ConnectPlayer(id string) (PlayerState, error) {
	return w.AddPlayer(id)
}

// AddPlayer inserts a player at a random free walkable tile.
func (w *AuthoritativeWorld) AddPlayer(id string) (PlayerState, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	spawn, err := w.randomSpawnLocked()
	if err != nil {
		return PlayerState{}, err
	}
	return w.dynamic.AddPlayer(id, spawn)
}

// AddPlayerAtTile inserts a player at a specific tile.
func (w *AuthoritativeWorld) AddPlayerAtTile(id string, tile TilePos) (PlayerState, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.stationary.InBounds(tile) {
		return PlayerState{}, errors.New("world: spawn tile out of bounds")
	}
	if !w.stationary.IsWalkable(tile) {
		return PlayerState{}, errors.New("world: spawn tile not walkable")
	}
	return w.dynamic.AddPlayer(id, tile)
}

// DisconnectPlayer removes a disconnected player from authoritative state.
func (w *AuthoritativeWorld) DisconnectPlayer(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.dynamic.RemovePlayer(id)
}

// RemovePlayer removes a player from authoritative state.
func (w *AuthoritativeWorld) RemovePlayer(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.dynamic.RemovePlayer(id)
}

// SetPlayerInput updates the server-side input intent used on subsequent ticks.
func (w *AuthoritativeWorld) SetPlayerInput(id string, input InputMask) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.dynamic.SetPlayerInput(id, input)
}

// GetPlayer returns the current authoritative state for a player.
func (w *AuthoritativeWorld) GetPlayer(id string) (PlayerState, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.dynamic.GetPlayer(id)
}

// Snapshot returns a deterministic copy of current authoritative state.
func (w *AuthoritativeWorld) Snapshot() WorldSnapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.dynamic.Snapshot()
}

// EncounterTemplates returns encounter archetypes loaded into runtime state.
func (w *AuthoritativeWorld) EncounterTemplates() []EncounterTemplate {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.dynamic.Encounters()
}

// WildPokemons returns active wild pokemons on the map.
func (w *AuthoritativeWorld) WildPokemons() []WildPokemon {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.dynamic.wildPokemonsSnapshot()
}

// Tick advances every player by dt seconds using server-authoritative movement.
func (w *AuthoritativeWorld) Tick(dt float64) TickResult {
	w.mu.Lock()
	defer w.mu.Unlock()

	if dt < 0 {
		dt = 0
	}

	step := func(fromTile TilePos, input InputMask, stepDT float64) (TilePos, bool, bool) {
		if stepDT <= 0 {
			return fromTile, false, false
		}

		toTile, moved, hit := w.stationary.MoveTile(fromTile, input)
		if !moved {
			return fromTile, false, hit
		}
		return toTile, true, false
	}

	tick, updatedAt, updates, snapshot := w.dynamic.Tick(dt, step)
	wildEncounters := w.dynamic.ProcessWildPokemons(updates, w.stationary.WalkableTiles())
	wildPokemons := w.dynamic.wildPokemonsSnapshot()
	return TickResult{
		Tick:           tick,
		DT:             dt,
		UpdatedAt:      updatedAt,
		Updates:        updates,
		Snapshot:       snapshot,
		WildEncounters: wildEncounters,
		WildPokemons:   wildPokemons,
	}
}

// Run starts a fixed-rate server loop until ctx is canceled.
func (w *AuthoritativeWorld) Run(ctx context.Context, tickInterval time.Duration) <-chan TickResult {
	ch := make(chan TickResult, 1)
	if tickInterval <= 0 {
		close(ch)
		return ch
	}

	go func() {
		// Closing channel, when the current go routine finishes
		defer close(ch)

		ticker := time.NewTicker(tickInterval)
		// Closing channel
		defer ticker.Stop()

		dt := tickInterval.Seconds()
		// Infinite loop
		for {
			// Case order doesn't matter for select statement
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				res := w.Tick(dt)
				select {
				case ch <- res:
				// This case occurs when channel is blocked sending result, but receives context for done from caller. Should terminate the function immedaitely
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return ch
}

func (w *AuthoritativeWorld) randomSpawnLocked() (TilePos, error) {
	walkable := w.stationary.WalkableTiles()
	candidates := make([]TilePos, 0, len(walkable))
	for _, tile := range walkable {
		if _, occupied := w.dynamic.occupancy[tile]; occupied {
			continue
		}
		candidates = append(candidates, tile)
	}

	if len(candidates) == 0 {
		return TilePos{}, errors.New("world: no walkable spawn tile found")
	}

	return candidates[w.rng.Intn(len(candidates))], nil
}
