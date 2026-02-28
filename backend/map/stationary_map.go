// Stationary map is the static terrain that persists.
// Stationary map includes:
// 1. Grid
// 2. Tile kinds
// 3. Encounter tables

package gamemap

import (
	"errors"
	"fmt"
)

// TileKind classifies terrain at a tile coordinate.
type TileKind uint8

const (
	TileWall       TileKind = iota // blocked
	TilePath                       // walkable
	TileGrass                      // walkable + random encounter
	TileWater                      // blocked (unless Surf is added later)
	TileHouseFloor                 // walkable
	TileDoor                       // walkable + warp trigger
)

// Pokemons defines one species roll inside a table.
type Pokemons struct {
	Species            string
	MinLevel, MaxLevel int
	Weight             int
}

// PokemonsTable defines encounter probability for a tile kind.
type PokemonsTable struct {
	ChancePerStep float64
	Slots         []Pokemons
}

// StationaryMap contains persistent terrain data (grid + tile metadata).
type StationaryMap struct {
	Name       string
	Grid       *Grid
	Tiles      []TileKind
	Encounters map[TileKind]PokemonsTable
}

// MapDef is kept as a compatibility alias for older call sites.
type MapDef = StationaryMap

// NewStationaryMap builds a stationary map from dimensions and default walkability.
func NewStationaryMap(name string, width, height int, tileSize float64, defaultWalkable bool) (*StationaryMap, error) {
	g, err := NewGrid(width, height, tileSize, defaultWalkable)
	if err != nil {
		return nil, err
	}
	return NewStationaryMapFromGrid(name, g)
}

// NewStationaryMapFromGrid wraps a bare collision grid as a stationary map.
func NewStationaryMapFromGrid(name string, g *Grid) (*StationaryMap, error) {
	if g == nil {
		return nil, errors.New("map: nil grid")
	}

	tiles := make([]TileKind, g.W*g.H)
	for y := 0; y < g.H; y++ {
		for x := 0; x < g.W; x++ {
			i := y*g.W + x
			if g.Walkable[i] {
				tiles[i] = TilePath
			} else {
				tiles[i] = TileWall
			}
		}
	}

	return &StationaryMap{
		Name:       name,
		Grid:       g,
		Tiles:      tiles,
		Encounters: map[TileKind]PokemonsTable{},
	}, nil
}

func (m *StationaryMap) idx(x, y int) int { return y*m.Grid.W + x }

func (m *StationaryMap) TileAt(t TilePos) (TileKind, bool) {
	if m == nil || m.Grid == nil || !m.Grid.InBounds(t) {
		return 0, false
	}
	if len(m.Tiles) != m.Grid.W*m.Grid.H {
		return 0, false
	}
	return m.Tiles[m.idx(t.X, t.Y)], true
}

// BuildStationaryMapFromASCII builds a StationaryMap from Pokemon-style ASCII rows.
//
// Legend:
//
//	# = wall/tree (blocked)
//	. = path (walkable)
//	G = tall grass (walkable + encounters)
//	~ = water (blocked)
//	H = house floor (walkable)
//	D = door (walkable)
//	S = spawn marker in legacy maps (walkable, treated as path)
func BuildStationaryMapFromASCII(name string, rows []string, tileSize float64) (*StationaryMap, error) {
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

	g, err := NewGrid(w, h, tileSize, false)
	if err != nil {
		return nil, err
	}

	tiles := make([]TileKind, w*h)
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
			case 'S':
				set(x, y, TilePath, true)
			default:
				return nil, fmt.Errorf("map: unsupported char '%c' at (%d,%d)", rows[y][x], x, y)
			}
		}
	}

	return &StationaryMap{
		Name:       name,
		Grid:       g,
		Tiles:      tiles,
		Encounters: map[TileKind]PokemonsTable{},
	}, nil
}

// BuildPokemonMapFromASCII is a compatibility wrapper.
func BuildPokemonMapFromASCII(name string, rows []string, tileSize float64) (*StationaryMap, error) {
	return BuildStationaryMapFromASCII(name, rows, tileSize)
}

// NewRoute1StationaryMap returns the sample Route 1 stationary map.
func NewRoute1StationaryMap(tileSize float64) (*StationaryMap, error) {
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

	m, err := BuildStationaryMapFromASCII("route_1", rows, tileSize)
	if err != nil {
		return nil, err
	}

	m.Encounters[TileGrass] = PokemonsTable{
		ChancePerStep: 0.15,
		Slots: []Pokemons{
			{Species: "Pidgey", MinLevel: 2, MaxLevel: 4, Weight: 45},
			{Species: "Rattata", MinLevel: 2, MaxLevel: 4, Weight: 45},
			{Species: "Caterpie", MinLevel: 2, MaxLevel: 3, Weight: 10},
		},
	}

	return m, nil
}

// NewRoute1 is a compatibility wrapper.
func NewRoute1(tileSize float64) (*StationaryMap, error) {
	return NewRoute1StationaryMap(tileSize)
}
