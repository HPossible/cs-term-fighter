package gamemap

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// TilePos is a grid coordinate (tile space).
type TilePos struct{ X, Y int }

// InputMask is the input intent the client sends (WASD pressed state).
type InputMask uint8

const (
	InUp    InputMask = 1
	InDown  InputMask = 2
	InLeft  InputMask = 4
	InRight InputMask = 8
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

func (k TileKind) IsWalkable() bool {
	return k != TileWall && k != TileWater
}

func tileKindFromASCII(ch byte) (TileKind, error) {
	switch ch {
	case '#':
		return TileWall, nil
	case '.':
		return TilePath, nil
	case 'G':
		return TileGrass, nil
	case '~':
		return TileWater, nil
	case 'H':
		return TileHouseFloor, nil
	case 'D':
		return TileDoor, nil
	case 'S':
		return TilePath, nil
	default:
		return 0, fmt.Errorf("map: unsupported char '%c'", ch)
	}
}

// StationaryMap is the static terrain persisted by the server.
// Tiles is indexed as Tiles[y][x].
type StationaryMap struct {
	Name          string       `json:"name,omitempty"`
	W             int          `json:"width"`
	H             int          `json:"height"`
	TileSize      float64      `json:"tileSize"`
	Walkable      []bool       `json:"walkable"`
	Tiles         [][]TileKind `json:"-"`
	walkableTiles []TilePos
}

// NewStationaryMap builds a stationary map from an ASCII map file.
//
// File format:
//
//	line 1: width (int)
//	line 2: height (int)
//	line 3: tile size (float)
//	next H lines: ASCII terrain rows with width W
func NewStationaryMap(name string, mapFilePath string) (*StationaryMap, error) {
	parsed, err := parseASCIIMapFile(mapFilePath)
	if err != nil {
		return nil, err
	}
	return buildStationaryMapFromParsed(name, parsed)
}

func NewStationaryMapFromDimensions(name string, width, height int, tileSize float64, defaultWalkable bool) (*StationaryMap, error) {
	m, err := newStationaryMapDimensions(name, width, height, tileSize)
	if err != nil {
		return nil, err
	}

	fillKind := TileWall
	if defaultWalkable {
		fillKind = TilePath
	}
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			m.setTileKind(x, y, fillKind)
		}
	}
	m.rebuildWalkableTiles()

	return m, nil
}

func newStationaryMapDimensions(name string, width, height int, tileSize float64) (*StationaryMap, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("map: width/height must be > 0")
	}
	if tileSize <= 0 {
		return nil, errors.New("map: tileSize must be > 0")
	}

	m := &StationaryMap{
		Name:     name,
		W:        width,
		H:        height,
		TileSize: tileSize,
		Walkable: make([]bool, width*height),
		Tiles:    make([][]TileKind, height),
	}
	for y := 0; y < height; y++ {
		m.Tiles[y] = make([]TileKind, width)
	}
	return m, nil
}

func (m *StationaryMap) Clone() *StationaryMap {
	if m == nil {
		return nil
	}

	clone := &StationaryMap{
		Name:          m.Name,
		W:             m.W,
		H:             m.H,
		TileSize:      m.TileSize,
		Walkable:      append([]bool(nil), m.Walkable...),
		Tiles:         make([][]TileKind, len(m.Tiles)),
		walkableTiles: append([]TilePos(nil), m.walkableTiles...),
	}

	for y := range m.Tiles {
		clone.Tiles[y] = append([]TileKind(nil), m.Tiles[y]...)
	}

	return clone
}

func (m *StationaryMap) idx(x, y int) int { return y*m.W + x }

func (m *StationaryMap) InBounds(t TilePos) bool {
	if m == nil {
		return false
	}
	return t.X >= 0 && t.X < m.W && t.Y >= 0 && t.Y < m.H
}

func (m *StationaryMap) IsWalkable(t TilePos) bool {
	if !m.InBounds(t) {
		return false
	}
	return m.Walkable[m.idx(t.X, t.Y)]
}

func (m *StationaryMap) WalkableTiles() []TilePos {
	if m == nil || len(m.walkableTiles) == 0 {
		return nil
	}
	return append([]TilePos(nil), m.walkableTiles...)
}

func (m *StationaryMap) SetWalkable(t TilePos, walkable bool) {
	if !m.InBounds(t) {
		return
	}
	m.Walkable[m.idx(t.X, t.Y)] = walkable
	if walkable {
		if m.Tiles[t.Y][t.X] == TileWall || m.Tiles[t.Y][t.X] == TileWater {
			m.Tiles[t.Y][t.X] = TilePath
		}
	} else if m.Tiles[t.Y][t.X].IsWalkable() {
		m.Tiles[t.Y][t.X] = TileWall
	}
	m.rebuildWalkableTiles()
}

func (m *StationaryMap) Fill(walkable bool) {
	fillKind := TileWall
	if walkable {
		fillKind = TilePath
	}
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			m.setTileKind(x, y, fillKind)
		}
	}
	m.rebuildWalkableTiles()
}

func (m *StationaryMap) TileAt(t TilePos) (TileKind, bool) {
	if !m.InBounds(t) {
		return 0, false
	}
	return m.Tiles[t.Y][t.X], true
}

func (m *StationaryMap) setTileKind(x, y int, kind TileKind) {
	m.Tiles[y][x] = kind
	m.Walkable[m.idx(x, y)] = kind.IsWalkable()
}

func (m *StationaryMap) rebuildWalkableTiles() {
	if m == nil {
		return
	}
	tiles := make([]TilePos, 0, m.W*m.H)
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			if !m.Walkable[m.idx(x, y)] {
				continue
			}
			tiles = append(tiles, TilePos{X: x, Y: y})
		}
	}
	m.walkableTiles = tiles
}

// MoveTile attempts to move exactly one tile using the given input.
// Returns destination tile, whether movement occurred, and whether terrain blocked movement.
func (m *StationaryMap) MoveTile(from TilePos, input InputMask) (to TilePos, moved bool, hit bool) {
	dx, dy, ok := discreteTileDelta(input)
	if !ok {
		return from, false, false
	}

	to = TilePos{X: from.X + dx, Y: from.Y + dy}
	if !m.IsWalkable(to) {
		return from, false, true
	}
	return to, true, false
}

func discreteTileDelta(input InputMask) (dx, dy int, ok bool) {
	left := input&InLeft != 0
	right := input&InRight != 0
	up := input&InUp != 0
	down := input&InDown != 0

	if left == right && up == down {
		return 0, 0, false
	}
	if left != right {
		if left {
			dx = -1
		} else {
			dx = 1
		}
	}
	if up != down {
		if up {
			dy = -1
		} else {
			dy = 1
		}
	}
	if dx == 0 && dy == 0 {
		return 0, 0, false
	}
	return dx, dy, true
}

// Map Building
// BuildStationaryMapFromASCII builds a StationaryMap from ASCII rows.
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

	return buildStationaryMapFromParsed(name, parsedASCIIMap{
		W:        w,
		H:        h,
		TileSize: tileSize,
		Rows:     rows,
	})
}

type parsedASCIIMap struct {
	W        int
	H        int
	TileSize float64
	Rows     []string
}

func splitMapFileLines(raw string) []string {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	lines := strings.Split(normalized, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func parseASCIIMapFile(path string) (parsedASCIIMap, error) {
	if strings.TrimSpace(path) == "" {
		return parsedASCIIMap{}, errors.New("map: empty map file path")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return parsedASCIIMap{}, fmt.Errorf("map: read map file: %w", err)
	}

	lines := splitMapFileLines(string(data))
	if len(lines) < 3 {
		return parsedASCIIMap{}, errors.New("map: map file must include width, height, tileSize, then rows")
	}

	w, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil {
		return parsedASCIIMap{}, fmt.Errorf("map: invalid width %q", lines[0])
	}
	h, err := strconv.Atoi(strings.TrimSpace(lines[1]))
	if err != nil {
		return parsedASCIIMap{}, fmt.Errorf("map: invalid height %q", lines[1])
	}
	tileSize, err := strconv.ParseFloat(strings.TrimSpace(lines[2]), 64)
	if err != nil {
		return parsedASCIIMap{}, fmt.Errorf("map: invalid tileSize %q", lines[2])
	}
	if len(lines) < 3+h {
		return parsedASCIIMap{}, fmt.Errorf("map: expected %d map rows, got %d", h, len(lines)-3)
	}

	rows := make([]string, h)
	for y := 0; y < h; y++ {
		row := lines[3+y]
		if len(row) != w {
			return parsedASCIIMap{}, fmt.Errorf("map: inconsistent row width at row %d", y)
		}
		rows[y] = row
	}

	for i := 3 + h; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "" {
			return parsedASCIIMap{}, fmt.Errorf("map: unexpected extra content at line %d", i+1)
		}
	}

	return parsedASCIIMap{
		W:        w,
		H:        h,
		TileSize: tileSize,
		Rows:     rows,
	}, nil
}

func buildStationaryMapFromParsed(name string, parsed parsedASCIIMap) (*StationaryMap, error) {
	m, err := newStationaryMapDimensions(name, parsed.W, parsed.H, parsed.TileSize)
	if err != nil {
		return nil, err
	}

	for y := 0; y < parsed.H; y++ {
		row := parsed.Rows[y]
		for x := 0; x < parsed.W; x++ {
			kind, parseErr := tileKindFromASCII(row[x])
			if parseErr != nil {
				return nil, fmt.Errorf("map: unsupported char '%c' at (%d,%d)", row[x], x, y)
			}
			m.setTileKind(x, y, kind)
		}
	}
	m.rebuildWalkableTiles()

	return m, nil
}
