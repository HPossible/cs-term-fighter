package gamemap

import (
	"context"
	"errors"
	"math/rand"
	"sync"
	"time"
)

// AuthoritativeWorldConfig configures server-side simulation.
// The runtime is now fully tile-based, so config is intentionally minimal.
type AuthoritativeWorldConfig struct{}

func (c AuthoritativeWorldConfig) normalize(m *StationaryMap) (AuthoritativeWorldConfig, error) {
	if m == nil || m.W <= 0 || m.H <= 0 {
		return c, errors.New("world: nil map")
	}
	return c, nil
}

// PlayerTickUpdate records one player's simulation result for a tick.
type PlayerTickUpdate struct {
	ID              string
	PrevPos         Vec2
	Pos             Vec2
	PrevTile        TilePos
	Tile            TilePos
	Input           InputMask
	HitTerrain      bool
	BlockedByPlayer bool
	EnteredNewTile  bool
}

// TickResult contains the authoritative state transition for a single tick.
type TickResult struct {
	Tick      uint64
	DT        float64
	UpdatedAt time.Time
	Updates   []PlayerTickUpdate
	Snapshot  WorldSnapshot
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

	return &AuthoritativeWorld{
		stationary: sm,
		dynamic:    NewDynamicMap(time.Now()),
		rng:        rand.New(rand.NewSource(time.Now().UnixNano())),
	}, nil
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
	return w.dynamic.AddPlayer(id, spawn, w.tileOfLocked)
}

// DisconnectPlayer removes a disconnected player from authoritative state.
func (w *AuthoritativeWorld) DisconnectPlayer(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.dynamic.RemovePlayer(id, w.tileOfLocked)
}

// RemovePlayer removes a player from authoritative state.
func (w *AuthoritativeWorld) RemovePlayer(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.dynamic.RemovePlayer(id, w.tileOfLocked)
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
	return w.dynamic.GetPlayer(id, w.tileOfLocked)
}

// Snapshot returns a deterministic copy of current authoritative state.
func (w *AuthoritativeWorld) Snapshot() WorldSnapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.dynamic.Snapshot(w.tileOfLocked)
}

// Tick advances every player by dt seconds using server-authoritative movement.
func (w *AuthoritativeWorld) Tick(dt float64) TickResult {
	w.mu.Lock()
	defer w.mu.Unlock()

	if dt < 0 {
		dt = 0
	}

	step := func(pos Vec2, input InputMask, stepDT float64) (Vec2, bool, bool) {
		return w.stepDiscreteLocked(pos, input, stepDT)
	}

	tick, updatedAt, updates, snapshot := w.dynamic.Tick(dt, step, w.tileOfLocked)
	return TickResult{
		Tick:      tick,
		DT:        dt,
		UpdatedAt: updatedAt,
		Updates:   updates,
		Snapshot:  snapshot,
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
		defer close(ch)

		ticker := time.NewTicker(tickInterval)
		defer ticker.Stop()

		dt := tickInterval.Seconds()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				res := w.Tick(dt)
				select {
				case ch <- res:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return ch
}

func (w *AuthoritativeWorld) randomSpawnLocked() (Vec2, error) {
	candidates := make([]TilePos, 0, w.stationary.W*w.stationary.H)
	for y := 0; y < w.stationary.H; y++ {
		for x := 0; x < w.stationary.W; x++ {
			tile := TilePos{X: x, Y: y}
			if !w.stationary.IsWalkable(tile) {
				continue
			}
			if _, occupied := w.dynamic.occupancy[tile]; occupied {
				continue
			}
			candidates = append(candidates, tile)
		}
	}

	if len(candidates) == 0 {
		return Vec2{}, errors.New("world: no walkable spawn tile found")
	}

	tile := candidates[w.rng.Intn(len(candidates))]
	return w.stationary.TileCenter(tile), nil
}

func (w *AuthoritativeWorld) tileOfLocked(pos Vec2) TilePos {
	return w.stationary.WorldToTile(pos)
}

func (w *AuthoritativeWorld) stepDiscreteLocked(pos Vec2, input InputMask, dt float64) (Vec2, bool, bool) {
	if dt <= 0 {
		return pos, false, false
	}

	fromTile := w.stationary.WorldToTile(pos)
	toTile, moved, hit := w.stationary.MoveTile(fromTile, input)
	if !moved {
		return pos, false, hit
	}
	return w.stationary.TileCenter(toTile), true, false
}
