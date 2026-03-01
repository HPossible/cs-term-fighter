package gamemap

import (
	"errors"
	"sort"
	"time"
)

// PlayerState is one authoritative runtime player state.
type PlayerState struct {
	ID                string
	Pos               Vec2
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
type DynamicStepFn func(pos Vec2, input InputMask, dt float64) (newPos Vec2, enteredNewTile bool, hit bool)

// TileLocator maps world-space coordinates to tile coordinates.
type TileLocator func(pos Vec2) TilePos

type dynamicPlayer struct {
	ID                string
	Pos               Vec2
	Input             InputMask
	LastHitTerrain    bool
	LastBlockedByPeer bool
	LastEnteredTile   bool
	LastTick          uint64
}

type tickCandidate struct {
	update PlayerTickUpdate
}

// DynamicMap owns runtime (non-persistent) world state.
type DynamicMap struct {
	players   map[string]*dynamicPlayer
	occupancy map[TilePos]string
	tick      uint64
	updatedAt time.Time
}

func NewDynamicMap(now time.Time) *DynamicMap {
	if now.IsZero() {
		now = time.Now()
	}
	return &DynamicMap{
		players:   make(map[string]*dynamicPlayer),
		occupancy: make(map[TilePos]string),
		updatedAt: now,
	}
}

func (m *DynamicMap) TickCount() uint64 {
	return m.tick
}

func (m *DynamicMap) AddPlayer(id string, spawn Vec2, tileOf TileLocator) (PlayerState, error) {
	var zero PlayerState
	if id == "" {
		return zero, errors.New("world: empty player id")
	}
	if _, exists := m.players[id]; exists {
		return zero, errors.New("world: player already exists")
	}

	p := &dynamicPlayer{
		ID:       id,
		Pos:      spawn,
		LastTick: m.tick,
	}

	spawnTile := tileOf(spawn)
	if _, occupied := m.occupancy[spawnTile]; occupied {
		return zero, errors.New("world: tile already occupied")
	}

	m.players[id] = p
	m.occupancy[spawnTile] = id
	m.updatedAt = time.Now()
	return m.playerState(p, tileOf), nil
}

func (m *DynamicMap) RemovePlayer(id string, tileOf TileLocator) bool {
	if _, ok := m.players[id]; !ok {
		return false
	}
	delete(m.players, id)
	m.rebuildOccupancy(tileOf)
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

func (m *DynamicMap) GetPlayer(id string, tileOf TileLocator) (PlayerState, bool) {
	p, ok := m.players[id]
	if !ok {
		return PlayerState{}, false
	}
	return m.playerState(p, tileOf), true
}

func (m *DynamicMap) Snapshot(tileOf TileLocator) WorldSnapshot {
	return m.snapshot(tileOf)
}

func (m *DynamicMap) Tick(dt float64, step DynamicStepFn, tileOf TileLocator) (tick uint64, updatedAt time.Time, updates []PlayerTickUpdate, snapshot WorldSnapshot) {
	ids := m.sortedPlayerIDs()
	candidates := make(map[string]tickCandidate, len(ids))
	for _, id := range ids {
		p := m.players[id]
		prevPos := p.Pos
		prevTile := tileOf(prevPos)
		nextPos, enteredNewTile, hitTerrain := step(prevPos, p.Input, dt)
		nextTile := tileOf(nextPos)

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
		nextPos := c.update.Pos
		enteredNewTile := c.update.EnteredNewTile
		blockedByPlayer := false

		if enteredNewTile {
			if occupantID, occupiedByPeer := occupied[nextTile]; occupiedByPeer && occupantID != id {
				nextPos = p.Pos
				nextTile = prevTile
				enteredNewTile = false
				blockedByPlayer = true
			} else {
				delete(occupied, prevTile)
				occupied[nextTile] = id
			}
		}

		p.Pos = nextPos
		p.LastHitTerrain = c.update.HitTerrain
		p.LastBlockedByPeer = blockedByPlayer
		p.LastEnteredTile = enteredNewTile

		c.update.Pos = nextPos
		c.update.Tile = nextTile
		c.update.EnteredNewTile = enteredNewTile
		c.update.BlockedByPlayer = blockedByPlayer

		updates = append(updates, c.update)
	}

	m.tick++
	now := time.Now()
	m.updatedAt = now
	for _, id := range ids {
		m.players[id].LastTick = m.tick
	}
	m.occupancy = occupied

	snapshot = m.snapshot(tileOf)
	return m.tick, now, updates, snapshot
}

func (m *DynamicMap) rebuildOccupancy(tileOf TileLocator) {
	m.occupancy = make(map[TilePos]string, len(m.players))
	for _, id := range m.sortedPlayerIDs() {
		p := m.players[id]
		tile := tileOf(p.Pos)
		if _, exists := m.occupancy[tile]; exists {
			continue
		}
		m.occupancy[tile] = id
	}
}

func (m *DynamicMap) snapshot(tileOf TileLocator) WorldSnapshot {
	players := make([]PlayerState, 0, len(m.players))
	for _, id := range m.sortedPlayerIDs() {
		players = append(players, m.playerState(m.players[id], tileOf))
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

func (m *DynamicMap) playerState(p *dynamicPlayer, tileOf TileLocator) PlayerState {
	return PlayerState{
		ID:                p.ID,
		Pos:               p.Pos,
		Tile:              tileOf(p.Pos),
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

