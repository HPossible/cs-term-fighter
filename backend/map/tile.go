// backend/map/pokemon_map.go
package gamemap

import (
	"errors"
	"fmt"
	"math/rand"
)

//////////////////////
// Tile + Map Layer  //
//////////////////////

type TileKind uint8

const (
	TileWall TileKind = iota // blocked
	TilePath                 // walkable
	TileGrass                // walkable + random encounter
	TileWater                // blocked (unless you add Surf later)
	TileHouseFloor           // walkable
	TileDoor                 // walkable + warp trigger
)

type EncounterSlot struct {
	Species          string
	MinLevel, MaxLevel int
	Weight           int // relative weight inside table
}

type EncounterTable struct {
	ChancePerStep float64       // e.g. 0.15 => 15% chance each step in grass
	Slots         []EncounterSlot
}

type Warp struct {
	From      TilePos
	TargetMap string
	To        TilePos
}

type MapDef struct {
	Name        string
	Grid        *Grid
	Tiles       []TileKind // len = W*H, same indexing as Walkable (row-major)
	PlayerSpawn TilePos
	Warps       []Warp

	// simplest approach: encounters keyed by tile type (usually just TileGrass)
	Encounters map[TileKind]EncounterTable
}

func (m *MapDef) idx(x, y int) int { return y*m.Grid.W + x }
func (m *MapDef) TileAt(t TilePos) (TileKind, bool) {
	if !m.Grid.InBounds(t) {
		return 0, false
	}
	return m.Tiles[m.idx(t.X, t.Y)], true
}

/////////////////////////////
// Encounters (server-side) //
/////////////////////////////

// Call this after a successful step onto `at`.
// If ok=true, you should transition player into battle state and send an encounter event to client.
func (m *MapDef) MaybeEncounterOnStep(rng *rand.Rand, at TilePos) (species string, level int, ok bool) {
	kind, in := m.TileAt(at)
	if !in {
		return "", 0, false
	}

	table, exists := m.Encounters[kind]
	if !exists || table.ChancePerStep <= 0 || len(table.Slots) == 0 {
		return "", 0, false
	}

	if rng.Float64() > table.ChancePerStep {
		return "", 0, false
	}

	// weighted pick
	total := 0
	for _, s := range table.Slots {
		if s.Weight > 0 {
			total += s.Weight
		}
	}
	if total <= 0 {
		return "", 0, false
	}

	r := rng.Intn(total)
	var picked EncounterSlot
	for _, s := range table.Slots {
		if s.Weight <= 0 {
			continue
		}
		r -= s.Weight
		if r < 0 {
			picked = s
			break
		}
	}

	// level roll
	if picked.MaxLevel < picked.MinLevel {
		picked.MaxLevel = picked.MinLevel
	}
	lv := picked.MinLevel
	if picked.MaxLevel > picked.MinLevel {
		lv = picked.MinLevel + rng.Intn(picked.MaxLevel-picked.MinLevel+1)
	}
	return picked.Species, lv, true
}

////////////////////////////////////
// Map Builder from ASCII + Legend //
////////////////////////////////////

// Legend:
//  # = wall/tree (blocked)
//  . = path (walkable)
//  G = tall grass (walkable + encounters)
//  ~ = water (blocked)
//  H = house floor (walkable)
//  D = door (walkable + warp trigger)
//  S = spawn (walkable, treated as path)
//
// NOTE: You can add more symbols later (ledges, bridges, caves, etc.).
func BuildPokemonMapFromASCII(name string, rows []string, tileSize float64) (*MapDef, error) {
	if len(rows) == 0 {
		return nil, errors.New("map: empty ascii")
	}
	w := len(rows[0])
	h := len(rows)
	for y := 0; y < h; y++ {
		if len(rows[y]) != w {
			return nil, fmt.Errorf("map: inconsistent row width at row %d", y)
		}
	}

	g, err := NewGrid(w, h, tileSize, false) // start all blocked; we’ll mark walkables explicitly
	if err != nil {
		return nil, err
	}

	tiles := make([]TileKind, w*h)
	spawn := TilePos{X: 1, Y: 1} // fallback if 'S' not provided
	foundSpawn := false
	var doors []TilePos

	set := func(x, y int, kind TileKind, walkable bool) {
		i := y*w + x
		tiles[i] = kind
		g.Walkable[i] = walkable
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			switch rows[y][x] {
			case '#':
				set(x, y, TileWall, false)
			case '.':
				set(x, y, TilePath, true)
			case 'G':
				set(x, y, TileGrass, true)
			case '~':
				set(x, y, TileWater, false)
			case 'H':
				set(x, y, TileHouseFloor, true)
			case 'D':
				set(x, y, TileDoor, true)
				doors = append(doors, TilePos{X: x, Y: y})
			case 'S':
				set(x, y, TilePath, true)
				spawn = TilePos{X: x, Y: y}
				foundSpawn = true
			default:
				return nil, fmt.Errorf("map: unsupported char '%c' at (%d,%d)", rows[y][x], x, y)
			}
		}
	}

	// If you want to ensure spawn is always on a walkable tile:
	if !foundSpawn {
		if near, ok := g.NearestWalkable(spawn, 8); ok {
			spawn = near
		}
	}

	// Example: define warps for doors (you’ll usually wire these per-map).
	// Here we just leave placeholders; you can replace TargetMap/To in your game config.
	warps := make([]Warp, 0, len(doors))
	for _, d := range doors {
		warps = append(warps, Warp{
			From:      d,
			TargetMap: "interior_placeholder",
			To:        TilePos{X: 2, Y: 2},
		})
	}

	return &MapDef{
		Name:        name,
		Grid:        g,
		Tiles:       tiles,
		PlayerSpawn: spawn,
		Warps:       warps,
		Encounters:  map[TileKind]EncounterTable{},
	}, nil
}

//////////////////////////////
// Example: “Route 1” map    //
//////////////////////////////

func NewRoute1(tileSize float64) (*MapDef, error) {
	// 32x16-ish small demo map:
	// - outer walls
	// - a path through the middle
	// - grass patches for encounters
	// - a lake
	// - a house with a door
	rows := []string{
		"################################",
		"#..............GGGGGG..........#",
		"#..S...........GGGGGG....~~~~..#",
		"#..............GGGGGG....~~~~..#",
		"#..............GGGGGG..........#",
		"#..............GGGGGG..........#",
		"#..................#############",
		"#..................#HHHHHHHHHH#",
		"#..................#HHHHHHHHHH#",
		"#..................#HHHHHHDHHH#",
		"#..................#HHHHHHHHHH#",
		"####################HHHHHHHHHH#",
		"#..............................#",
		"#........GGGGG........GGGGG....#",
		"#........GGGGG........GGGGG....#",
		"################################",
	}

	m, err := BuildPokemonMapFromASCII("route_1", rows, tileSize)
	if err != nil {
		return nil, err
	}

	// Encounters in grass: simple early-game table
	m.Encounters[TileGrass] = EncounterTable{
		ChancePerStep: 0.15, // 15% per step in grass
		Slots: []EncounterSlot{
			{Species: "Pidgey", MinLevel: 2, MaxLevel: 4, Weight: 45},
			{Species: "Rattata", MinLevel: 2, MaxLevel: 4, Weight: 45},
			{Species: "Caterpie", MinLevel: 2, MaxLevel: 3, Weight: 10},
		},
	}

	// If you want: wire the first door warp to an actual interior map
	// (Example: warp into "house_1" at (2,2))
	for i := range m.Warps {
		m.Warps[i].TargetMap = "house_1"
		m.Warps[i].To = TilePos{X: 2, Y: 2}
	}

	return m, nil
}

//////////////////////////////
// Example: House interior    //
//////////////////////////////

func NewHouse1(tileSize float64) (*MapDef, error) {
	rows := []string{
		"##########",
		"#HHHHHHHH#",
		"#HHHHHHHH#",
		"#HHHHDHHH#",
		"#HHHHHHHH#",
		"##########",
	}

	m, err := BuildPokemonMapFromASCII("house_1", rows, tileSize)
	if err != nil {
		return nil, err
	}

	// Inside house: no encounters
	m.Encounters = map[TileKind]EncounterTable{}

	// Door goes back to route_1 (you can set exact coordinates to align with route door)
	for i := range m.Warps {
		m.Warps[i].TargetMap = "route_1"
		m.Warps[i].To = TilePos{X: 24, Y: 9} // example: position near the route's door
	}

	// spawn can be near the entry
	m.PlayerSpawn = TilePos{X: 4, Y: 3}
	return m, nil
}
