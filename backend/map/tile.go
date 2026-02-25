// backend/map/pokemon_map.go
package gamemap

import (
	"errors"
	"fmt"
)

//////////////////////
// Tile + Map Layer  //
//////////////////////

type TileKind uint8

// Individual Tile Types
const (
	TileWall TileKind = iota // blocked
	TilePath                 // walkable
	TileGrass                // walkable + random encounter
	TileWater                // blocked (unless you add Surf later)
	TileHouseFloor           // walkable
	TileDoor                 // walkable + warp trigger
)

// Individual monster's information, attributes include 1. species 2. level range 3. probability of appearing out of all possible monsters
type EncounterSlot struct {
	Species          string
	MinLevel, MaxLevel int
	Weight           int
}

// Each tile type's chances of invoking a monster, with its unique monster generation probability distribution
type EncounterTable struct {
	ChancePerStep float64       // e.g. 0.15 => 15% chance each step in grass
	Slots         []EncounterSlot
}


// PlayerSpawn refers to the default player spawn location when entering a map or respawning into a map
type MapDef struct {
	Name        string
	Grid        *Grid
	Tiles       []TileKind
	PlayerSpawn TilePos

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











////////////////////////////////////
// Map Builder from ASCII + Legend //
////////////////////////////////////

// Legend:
//  # = wall/tree (blocked)
//  . = path (walkable)
//  G = tall grass (walkable + encounters)
//  ~ = water (blocked)
//  H = house floor (walkable)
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


	return &MapDef{
		Name:        name,
		Grid:        g,
		Tiles:       tiles,
		PlayerSpawn: spawn,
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
		"#..................#HHHHHHHHHHH#",
		"#..................#HHHHHHHHHHH#",
		"#..................#HHHHHHHHHHH#",
		"#..................#HHHHHHHHHHH#",
		"####################HHHHHHHHHHH#",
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

	return m, nil
}






