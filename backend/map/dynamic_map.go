package gamemap

import (
	"errors"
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

// DynamicMap owns runtime (non-persistent) world state.
type DynamicMap struct {
	players    map[string]*dynamicPlayer
	occupancy  map[TilePos]string
	encounters []EncounterTemplate
	tick       uint64
	updatedAt  time.Time
}

func NewDynamicMap(now time.Time) *DynamicMap {
	if now.IsZero() {
		now = time.Now()
	}
	encounters := loadDefaultEncounterTemplates()
	return &DynamicMap{
		players:    make(map[string]*dynamicPlayer),
		occupancy:  make(map[TilePos]string),
		encounters: encounters,
		updatedAt:  now,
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
	now := time.Now()
	m.updatedAt = now
	for _, id := range ids {
		m.players[id].LastTick = m.tick
	}
	m.occupancy = occupied

	snapshot = m.snapshot()
	return m.tick, now, updates, snapshot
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
