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

// Vec2 is a continuous world coordinate (authoritative position).
type Vec2 struct{ X, Y float64 }

func (a Vec2) Add(b Vec2) Vec2 { return Vec2{a.X + b.X, a.Y + b.Y} }
func (a Vec2) Mul(s float64) Vec2 { return Vec2{a.X * s, a.Y * s} }
func (a Vec2) Len() float64 { return math.Hypot(a.X, a.Y) }

func (a Vec2) Normalize() Vec2 {
	l := a.Len()
	if l <= 1e-9 {
		return Vec2{}
	}
	return Vec2{a.X / l, a.Y / l}
}

// InputMask is the input intent the client sends (WASD pressed state).
type InputMask uint8

const (
	InUp InputMask = 1
	InDown InputMask = 2
	InLeft InputMask = 4
	InRight InputMask = 8
)

// DirVec converts input to a normalized direction vector.
// (Diagonal gets normalized so speed stays constant.)
func (in InputMask) DirVec() Vec2 {
	var x, y float64
	if in&InLeft != 0 {
		x -= 1
	}
	if in&InRight != 0 {
		x += 1
	}
	if in&InUp != 0 {
		y -= 1
	}
	if in&InDown != 0 {
		y += 1
	}
	return (Vec2{X: x, Y: y}).Normalize()
}








//////////////////////
// Grid (Collision)  //
//////////////////////

// Grid is a 2D tile mesh with a walkability mask.
// Walkable is stored in row-major order: idx = y*W + x.
// TileSize is world units per tile (e.g., 32px).
type Grid struct {
	W, H     int
	TileSize float64
	Walkable []bool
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
		Walkable: make([]bool, w*h), // default false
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

// NearestWalkable finds the nearest walkable tile within maxRadius tiles (8-way BFS).
func (g *Grid) NearestWalkable(start TilePos, maxRadius int) (TilePos, bool) {
	if g.IsWalkable(start) {
		return start, true
	}

	type node struct {
		TilePos
		d int
	}

	seen := make(map[TilePos]bool, 256)
	q := []node{{TilePos: start, d: 0}}
	seen[start] = true

	dirs := []TilePos{
		{X: 1, Y: 0}, {X: -1, Y: 0}, {X: 0, Y: 1}, {X: 0, Y: -1},
		{X: 1, Y: 1}, {X: 1, Y: -1}, {X: -1, Y: 1}, {X: -1, Y: -1},
	}

	for len(q) > 0 {
		cur := q[0]
		q = q[1:]

		if cur.d > maxRadius {
			continue
		}
		if g.IsWalkable(cur.TilePos) {
			return cur.TilePos, true
		}

		for _, d := range dirs {
			n := TilePos{X: cur.X + d.X, Y: cur.Y + d.Y}
			if !g.InBounds(n) || seen[n] {
				continue
			}
			seen[n] = true
			q = append(q, node{TilePos: n, d: cur.d + 1})
		}
	}

	return TilePos{}, false
}







/////////////////////////////
// Continuous Collision (2D)
/////////////////////////////

// CollidesCircle returns true if a circle at world position p overlaps any blocked tile.
// Out-of-bounds is treated as solid.
func (g *Grid) CollidesCircle(p Vec2, radius float64) bool {
	ts := g.TileSize

	minX := int(math.Floor((p.X - radius) / ts))
	maxX := int(math.Floor((p.X + radius) / ts))
	minY := int(math.Floor((p.Y - radius) / ts))
	maxY := int(math.Floor((p.Y + radius) / ts))

	for ty := minY; ty <= maxY; ty++ {
		for tx := minX; tx <= maxX; tx++ {
			t := TilePos{X: tx, Y: ty}
			if !g.InBounds(t) {
				return true
			}
			if g.IsWalkable(t) {
				continue
			}

			// Computing the Tile bounding box
			x0 := float64(tx) * ts
			y0 := float64(ty) * ts
			x1 := x0 + ts
			y1 := y0 + ts

			// Closest point on Tile bounding box to circle center
			cx := clamp(p.X, x0, x1)
			cy := clamp(p.Y, y0, y1)

			dx := p.X - cx
			dy := p.Y - cy
			if dx*dx+dy*dy <= radius*radius {
				return true
			}
		}
	}
	return false
}




// MoveWithCollision applies a continuous delta move and resolves collisions.
// It substeps to avoid tunneling and uses X-then-Y resolution for wall sliding.
func (g *Grid) MoveWithCollision(pos Vec2, delta Vec2, radius float64) (newPos Vec2, hit bool) {
	// Cap each substep to reduce tunneling (quarter tile is a good default).
	maxStep := g.TileSize * 0.25
	dist := delta.Len()

	steps := 1
	if dist > maxStep {
		steps = int(math.Ceil(dist / maxStep))
	}
	step := delta.Mul(1.0 / float64(steps))

	p := pos
	for i := 0; i < steps; i++ {
		// try X
		tryX := Vec2{X: p.X + step.X, Y: p.Y}
		if !g.CollidesCircle(tryX, radius) {
			p = tryX
		} else {
			hit = true
		}
		// try Y
		tryY := Vec2{X: p.X, Y: p.Y + step.Y}
		if !g.CollidesCircle(tryY, radius) {
			p = tryY
		} else {
			hit = true
		}
	}
	return p, hit
}





// Step integrates WASD input into continuous motion for one server tick.
// speed is world units/sec, dt is seconds/tick.
// Returns new position plus whether you crossed into a new tile (useful for encounters/doors).
func (g *Grid) Step(pos Vec2, input InputMask, speed, dt, radius float64) (newPos Vec2, enteredNewTile bool, hit bool) {
	prevTile := g.WorldToTile(pos)

	dir := input.DirVec()
	delta := dir.Mul(speed * dt)

	newPos, hit = g.MoveWithCollision(pos, delta, radius)

	newTile := g.WorldToTile(newPos)
	enteredNewTile = (newTile.X != prevTile.X) || (newTile.Y != prevTile.Y)
	return newPos, enteredNewTile, hit
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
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
