package gamemap

import (
	"errors"
	"fmt"
	"math"
)

//////////////////////
// Basic Data Types  //
//////////////////////

// TilePos is a grid coordinate (tile space).
type TilePos struct{ X, Y int }

// Vec2 is a continuous world coordinate.
type Vec2 struct{ X, Y float64 }

// InputMask is the input intent the client sends (WASD pressed state).
type InputMask uint8

const (
	InUp    InputMask = 1
	InDown  InputMask = 2
	InLeft  InputMask = 4
	InRight InputMask = 8
)

//////////////////////
// Grid (Collision)  //
//////////////////////

// Grid is a 2D tile mesh with a walkability mask.
// Walkable is stored in row-major order: idx = y*W + x.
// TileSize is world units per tile (e.g., 32px).
type Grid struct {
	W        int     `json:"width"`
	H        int     `json:"height"`
	TileSize float64 `json:"tileSize"`
	Walkable []bool  `json:"walkable"`
}

// Clone returns a deep copy safe for read-only transport payloads.
func (g *Grid) Clone() *Grid {
	if g == nil {
		return nil
	}
	return &Grid{
		W:        g.W,
		H:        g.H,
		TileSize: g.TileSize,
		Walkable: append([]bool(nil), g.Walkable...),
	}
}

func NewGrid(w, h int, tileSize float64, defaultWalkable bool) (*Grid, error) {
	if w <= 0 || h <= 0 {
		return nil, errors.New("grid: width/height must be > 0")
	}
	if tileSize <= 0 {
		return nil, errors.New("grid: tileSize must be > 0")
	}
	g := &Grid{
		W:        w,
		H:        h,
		TileSize: tileSize,
		Walkable: make([]bool, w*h),
	}
	if defaultWalkable {
		for i := range g.Walkable {
			g.Walkable[i] = true
		}
	}
	return g, nil
}

func (g *Grid) idx(x, y int) int { return y*g.W + x }

func (g *Grid) InBounds(t TilePos) bool {
	return t.X >= 0 && t.X < g.W && t.Y >= 0 && t.Y < g.H
}

func (g *Grid) IsWalkable(t TilePos) bool {
	if !g.InBounds(t) {
		return false
	}
	return g.Walkable[g.idx(t.X, t.Y)]
}

func (g *Grid) SetWalkable(t TilePos, walkable bool) {
	if !g.InBounds(t) {
		return
	}
	g.Walkable[g.idx(t.X, t.Y)] = walkable
}

func (g *Grid) Fill(walkable bool) {
	for i := range g.Walkable {
		g.Walkable[i] = walkable
	}
}

/////////////////////////////
// World <-> Tile Conversion
/////////////////////////////

func (g *Grid) WorldToTile(p Vec2) TilePos {
	return TilePos{
		X: int(math.Floor(p.X / g.TileSize)),
		Y: int(math.Floor(p.Y / g.TileSize)),
	}
}

func (g *Grid) TileCenter(t TilePos) Vec2 {
	return Vec2{
		X: (float64(t.X) + 0.5) * g.TileSize,
		Y: (float64(t.Y) + 0.5) * g.TileSize,
	}
}

// MoveTile attempts to move exactly one tile using the given input.
// Returns the destination tile, whether movement occurred, and whether terrain blocked movement.
func (g *Grid) MoveTile(from TilePos, input InputMask) (to TilePos, moved bool, hit bool) {
	dx, dy, ok := discreteTileDelta(input)
	if !ok {
		return from, false, false
	}

	to = TilePos{X: from.X + dx, Y: from.Y + dy}
	if !g.IsWalkable(to) {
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

//////////////////////
// Debug Builders    //
//////////////////////

// FromASCII builds a walkability grid from ASCII rows.
// '.' = walkable, '#' = blocked.
func FromASCII(rows []string, tileSize float64) (*Grid, error) {
	if len(rows) == 0 {
		return nil, errors.New("grid: empty ascii")
	}
	w := len(rows[0])
	h := len(rows)
	for i := 0; i < h; i++ {
		if len(rows[i]) != w {
			return nil, fmt.Errorf("grid: inconsistent row width at row %d", i)
		}
	}

	g, err := NewGrid(w, h, tileSize, false)
	if err != nil {
		return nil, err
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			switch rows[y][x] {
			case '.':
				g.Walkable[g.idx(x, y)] = true
			case '#':
				g.Walkable[g.idx(x, y)] = false
			default:
				return nil, fmt.Errorf("grid: unsupported char '%c' at (%d,%d)", rows[y][x], x, y)
			}
		}
	}
	return g, nil
}
