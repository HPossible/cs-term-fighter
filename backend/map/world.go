package gamemap

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"
)

// AuthoritativeWorldConfig configures server-side movement simulation.
type AuthoritativeWorldConfig struct {
	// Default movement speed in world units / second.
	DefaultSpeed float64
	// Default player collision radius in world units.
	DefaultRadius float64
	// If true, AddPlayer will snap blocked spawns to a nearby walkable tile.
	SnapSpawnToNearestWalkable bool
	// Max BFS radius (in tiles) used when snapping spawns.
	SpawnSnapRadius int
}

// Applying default configuration to the current server AuthoritativeWorldConfig struct
func (c AuthoritativeWorldConfig) normalize(g *Grid) (AuthoritativeWorldConfig, error) {
	if g == nil {
		return c, errors.New("world: nil grid")
	}

	if c.DefaultSpeed == 0 {
		c.DefaultSpeed = g.TileSize * 3 // ~3 tiles/sec feels OK for top-down movement.
	}
	if c.DefaultRadius == 0 {
		c.DefaultRadius = g.TileSize * 0.25
	}
	if c.SpawnSnapRadius == 0 {
		c.SpawnSnapRadius = 8
	}

	if c.DefaultSpeed <= 0 {
		return c, errors.New("world: DefaultSpeed must be > 0")
	}
	if c.DefaultRadius < 0 {
		return c, errors.New("world: DefaultRadius must be >= 0")
	}
	if c.SpawnSnapRadius < 0 {
		return c, errors.New("world: SpawnSnapRadius must be >= 0")
	}
	return c, nil
}

// PlayerState is the authoritative server state for a player at a point in time.
type PlayerState struct {
	ID                string
	Pos               Vec2
	Tile              TilePos
	Input             InputMask
	Speed             float64
	Radius            float64
	LastHitTerrain    bool // Potential
	LastBlockedByPeer bool
	LastEnteredTile   bool
	LastTick          uint64
}

// TileOccupancy is a snapshot-friendly occupancy record.
type TileOccupancy struct {
	Tile      TilePos
	PlayerIDs []string
}

// WorldSnapshot is a read-only view of authoritative state after a tick.
type WorldSnapshot struct {
	Tick      uint64
	UpdatedAt time.Time
	Players   []PlayerState
	Occupancy []TileOccupancy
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

// AuthoritativeWorld hosts players on a shared grid and advances them server-side each tick.
type AuthoritativeWorld struct {
	mu        sync.RWMutex // Lock
	grid      *Grid
	mapDef    *MapDef
	cfg       AuthoritativeWorldConfig
	players   map[string]*serverPlayer
	occupancy map[TilePos][]string
	tick      uint64
	updatedAt time.Time
}

type serverPlayer struct {
	ID                string
	Pos               Vec2
	Input             InputMask
	Speed             float64
	Radius            float64
	LastHitTerrain    bool
	LastBlockedByPeer bool
	LastEnteredTile   bool
	LastTick          uint64
}

type tickCandidate struct {
	update PlayerTickUpdate
}

// NewAuthoritativeWorld constructs a server-side simulation world (AuthoritativeWorld struct instance) over a collision grid.
func NewAuthoritativeWorld(g *Grid, cfg AuthoritativeWorldConfig) (*AuthoritativeWorld, error) {
	cfg, err := cfg.normalize(g)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	return &AuthoritativeWorld{
		grid:      g,
		cfg:       cfg,
		players:   make(map[string]*serverPlayer),
		occupancy: make(map[TilePos][]string),
		updatedAt: now,
	}, nil
}

// NewAuthoritativeWorldFromMap constructs a world (Tiles + Grid) from a Pokemon-style map definition.
func NewAuthoritativeWorldFromMap(m *MapDef, cfg AuthoritativeWorldConfig) (*AuthoritativeWorld, error) {
	if m == nil || m.Grid == nil {
		return nil, errors.New("world: nil map definition or grid")
	}
	w, err := NewAuthoritativeWorld(m.Grid, cfg)
	if err != nil {
		return nil, err
	}
	w.mapDef = m
	return w, nil
}

func (w *AuthoritativeWorld) Grid() *Grid {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.grid
}

func (w *AuthoritativeWorld) TickCount() uint64 {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.tick
}

// ConnectPlayer inserts a newly connected player at the world default spawn.
// If map metadata is available, map.PlayerSpawn is used; otherwise the nearest
// walkable tile from origin is used.
func (w *AuthoritativeWorld) ConnectPlayer(id string) (PlayerState, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	spawn, err := w.defaultSpawnLocked()
	if err != nil {
		return PlayerState{}, err
	}
	return w.addPlayerLocked(id, spawn)
}

// AddPlayer inserts a player into authoritative state at the given world position.
// If spawn is blocked and snapping is enabled, the player is placed at the nearest walkable tile center.
func (w *AuthoritativeWorld) AddPlayer(id string, spawn Vec2) (PlayerState, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.addPlayerLocked(id, spawn)
}

func (w *AuthoritativeWorld) addPlayerLocked(id string, spawn Vec2) (PlayerState, error) {
	var zero PlayerState
	if id == "" {
		return zero, errors.New("world: empty player id")
	}
	if _, exists := w.players[id]; exists {
		return zero, errors.New("world: player already exists")
	}

	pos, err := w.resolveSpawnLocked(spawn)
	if err != nil {
		return zero, err
	}

	p := &serverPlayer{
		ID:       id,
		Pos:      pos,
		Speed:    w.cfg.DefaultSpeed,
		Radius:   w.cfg.DefaultRadius,
		LastTick: w.tick,
	}

	w.players[id] = p
	w.rebuildOccupancyLocked()
	w.updatedAt = time.Now()
	return w.playerStateLocked(p), nil
}

// AddPlayerAtTile inserts a player at the center of a tile.
func (w *AuthoritativeWorld) AddPlayerAtTile(id string, tile TilePos) (PlayerState, error) {
	return w.AddPlayer(id, tileCenter(w.grid, tile))
}

// DisconnectPlayer removes a disconnected player from authoritative state.
func (w *AuthoritativeWorld) DisconnectPlayer(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.removePlayerLocked(id)
}

// RemovePlayer removes a player from authoritative state.
func (w *AuthoritativeWorld) RemovePlayer(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.removePlayerLocked(id)
}

func (w *AuthoritativeWorld) removePlayerLocked(id string) bool {
	if _, ok := w.players[id]; !ok {
		return false
	}
	delete(w.players, id)
	w.rebuildOccupancyLocked()
	w.updatedAt = time.Now()
	return true
}

// SetPlayerInput updates the server-side input intent used on subsequent ticks.
func (w *AuthoritativeWorld) SetPlayerInput(id string, input InputMask) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	p, ok := w.players[id]
	if !ok {
		return errors.New("world: player not found")
	}
	p.Input = input
	w.updatedAt = time.Now()
	return nil
}

// SetPlayerMovementParams overrides movement speed/radius for a player.
func (w *AuthoritativeWorld) SetPlayerMovementParams(id string, speed, radius float64) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if speed <= 0 {
		return errors.New("world: speed must be > 0")
	}
	if radius < 0 {
		return errors.New("world: radius must be >= 0")
	}
	p, ok := w.players[id]
	if !ok {
		return errors.New("world: player not found")
	}
	p.Speed = speed
	p.Radius = radius
	w.updatedAt = time.Now()
	return nil
}

// GetPlayer returns the current authoritative state for a player.
func (w *AuthoritativeWorld) GetPlayer(id string) (PlayerState, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()

	p, ok := w.players[id]
	if !ok {
		return PlayerState{}, false
	}
	return w.playerStateLocked(p), true
}

// Snapshot returns a deterministic copy of current authoritative state.
func (w *AuthoritativeWorld) Snapshot() WorldSnapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.snapshotLocked()
}

// Tick advances every player by dt seconds using server-authoritative movement.
// Updates are deterministic: players are processed in lexicographic player ID order.
func (w *AuthoritativeWorld) Tick(dt float64) TickResult {
	w.mu.Lock()
	defer w.mu.Unlock()

	if dt < 0 {
		dt = 0
	}

	ids := w.sortedPlayerIDsLocked()
	// Initialize a map with key type (string) and value type (tickCandidate), approximate size of len(ids)
	candidates := make(map[string]tickCandidate, len(ids))
	for _, id := range ids {
		p := w.players[id]
		prevPos := p.Pos
		prevTile := w.grid.WorldToTile(prevPos)
		nextPos, enteredNewTile, hitTerrain := w.grid.Step(prevPos, p.Input, p.Speed, dt, p.Radius)
		nextTile := w.grid.WorldToTile(nextPos)

		update := PlayerTickUpdate{
			ID:             id,
			PrevPos:        prevPos,
			Pos:            nextPos,
			PrevTile:       prevTile,
			Tile:           nextTile,
			Input:          p.Input,
			HitTerrain:     hitTerrain,
			EnteredNewTile: enteredNewTile,
		}
		candidates[id] = tickCandidate{update: update}
	}

	updates := make([]PlayerTickUpdate, 0, len(ids))
	for _, id := range ids {
		c := candidates[id]
		p := w.players[id]

		p.Pos = c.update.Pos
		p.LastHitTerrain = c.update.HitTerrain
		p.LastBlockedByPeer = c.update.BlockedByPlayer
		p.LastEnteredTile = c.update.EnteredNewTile

		updates = append(updates, c.update)
	}

	w.tick++
	now := time.Now()
	w.updatedAt = now
	for _, id := range ids {
		w.players[id].LastTick = w.tick
	}
	w.rebuildOccupancyLocked()

	snap := w.snapshotLocked()
	return TickResult{
		Tick:      w.tick,
		DT:        dt,
		UpdatedAt: now,
		Updates:   updates,
		Snapshot:  snap,
	}
}

// Run starts a fixed-rate server loop until ctx is canceled.
// Input Parameters:
// 		1. Ctx:
// 		2. tickInterval: duration for each tickInterval in units of miliseconds
// 		3. AuthoritativeWorld: pointer to the world state object
// Output:
// 		1. Receive only channel of TickResult
// Channels:
// 		1. Motivation:
// 			a.) returning channels allow sending a dynamic stream of updated world after every tick.
// 			b.) doing otherwise would cause the run function to block forever in infinite loop without returning anything
// 		2. Closing:	Channels should be closed when
// 			a.) Sender is done sending forever
// 			b.) Sender want receiver to know "no more values are coming"
// Context:
// 		1. Motivation: A context.Context is a control signal object that lets one part of your program tell another part:
// 			a.) stop now (cancellation)
// 			b.) (optionally) stop by this deadline/time
// 			c.) (optionally) carry request-scoped values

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

func (w *AuthoritativeWorld) defaultSpawnLocked() (Vec2, error) {
	if w.mapDef != nil {
		return tileCenter(w.grid, w.mapDef.PlayerSpawn), nil
	}

	start := TilePos{X: 0, Y: 0}
	maxRadius := w.grid.W
	if w.grid.H > maxRadius {
		maxRadius = w.grid.H
	}
	if maxRadius < 1 {
		maxRadius = 1
	}

	tile, ok := w.grid.NearestWalkable(start, maxRadius)
	if !ok {
		return Vec2{}, errors.New("world: no walkable spawn tile found")
	}
	return tileCenter(w.grid, tile), nil
}

func (w *AuthoritativeWorld) resolveSpawnLocked(spawn Vec2) (Vec2, error) {
	if !w.grid.CollidesCircle(spawn, w.cfg.DefaultRadius) {
		return spawn, nil
	}
	if !w.cfg.SnapSpawnToNearestWalkable {
		return Vec2{}, errors.New("world: spawn collides with terrain")
	}

	startTile := w.grid.WorldToTile(spawn)
	tile, ok := w.grid.NearestWalkable(startTile, w.cfg.SpawnSnapRadius)
	if !ok {
		return Vec2{}, errors.New("world: no walkable spawn tile found")
	}

	pos := tileCenter(w.grid, tile)
	if w.grid.CollidesCircle(pos, w.cfg.DefaultRadius) {
		return Vec2{}, errors.New("world: snapped spawn still collides")
	}
	return pos, nil
}

func (w *AuthoritativeWorld) rebuildOccupancyLocked() {
	w.occupancy = make(map[TilePos][]string, len(w.players))
	for _, id := range w.sortedPlayerIDsLocked() {
		p := w.players[id]
		tile := w.grid.WorldToTile(p.Pos)
		w.occupancy[tile] = append(w.occupancy[tile], id)
	}
}

func (w *AuthoritativeWorld) snapshotLocked() WorldSnapshot {
	players := make([]PlayerState, 0, len(w.players))
	for _, id := range w.sortedPlayerIDsLocked() {
		players = append(players, w.playerStateLocked(w.players[id]))
	}

	tiles := make([]TilePos, 0, len(w.occupancy))
	for tile := range w.occupancy {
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
		ids := append([]string(nil), w.occupancy[tile]...)
		sort.Strings(ids)
		occupancy = append(occupancy, TileOccupancy{
			Tile:      tile,
			PlayerIDs: ids,
		})
	}

	return WorldSnapshot{
		Tick:      w.tick,
		UpdatedAt: w.updatedAt,
		Players:   players,
		Occupancy: occupancy,
	}
}

func (w *AuthoritativeWorld) playerStateLocked(p *serverPlayer) PlayerState {
	return PlayerState{
		ID:                p.ID,
		Pos:               p.Pos,
		Tile:              w.grid.WorldToTile(p.Pos),
		Input:             p.Input,
		Speed:             p.Speed,
		Radius:            p.Radius,
		LastHitTerrain:    p.LastHitTerrain,
		LastBlockedByPeer: p.LastBlockedByPeer,
		LastEnteredTile:   p.LastEnteredTile,
		LastTick:          p.LastTick,
	}
}

func (w *AuthoritativeWorld) sortedPlayerIDsLocked() []string {
	// make parameters:
	// 		1. Type
	//		2. Current size
	// 		3. Capacity
	ids := make([]string, 0, len(w.players))
	for id := range w.players {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func tileCenter(g *Grid, t TilePos) Vec2 {
	return Vec2{
		X: (float64(t.X) + 0.5) * g.TileSize,
		Y: (float64(t.Y) + 0.5) * g.TileSize,
	}
}
