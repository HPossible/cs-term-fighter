//go:build ignore
// +build ignore

// nav.go
// Server-side 2D map navigation (A* pathfinding + authoritative movement simulation).
//
// Features:
// - Grid/tile map with walkability
// - A* pathfinding (8-direction, with anti-corner-cutting)
// - "Click-to-move": client sends target world position; server finds path, then simulates movement each tick
// - Optional: snap target to nearest walkable tile if user clicks on blocked tile
//
// Typical wuxia web game behavior:
// - Player clicks ground -> character walks along shortest path avoiding obstacles
// - Server is authoritative: client can't teleport or walk through walls

package main

import (
	"container/heap"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"sync"
	"time"
)

//////////////////////
// Basic Data Types  //
//////////////////////

type TilePos struct{ X, Y int } // tile coordinates (grid)
type Vec2 struct{ X, Y float64 } // world coordinates (pixels or meters; your choice)

func (a Vec2) Sub(b Vec2) Vec2 { return Vec2{a.X - b.X, a.Y - b.Y} }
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

//////////////////////
// Map + Conversion  //
//////////////////////

type GridMap struct {
	W, H     int
	TileSize float64      // world units per tile (e.g., 32px)
	Walkable []bool       // len = W*H, true if tile can be walked
}

// Index in 1D array
func (m *GridMap) idx(x, y int) int { return y*m.W + x }

func (m *GridMap) InBounds(t TilePos) bool {
	return t.X >= 0 && t.X < m.W && t.Y >= 0 && t.Y < m.H
}

func (m *GridMap) IsWalkable(t TilePos) bool {
	if !m.InBounds(t) {
		return false
	}
	return m.Walkable[m.idx(t.X, t.Y)]
}

// Convert world pos to tile pos.
// For top-down 2D grid: tile = floor(world/tileSize).
func (m *GridMap) WorldToTile(p Vec2) TilePos {
	return TilePos{
		X: int(math.Floor(p.X / m.TileSize)),
		Y: int(math.Floor(p.Y / m.TileSize)),
	}
}

// Convert tile center to world pos (waypoint).
func (m *GridMap) TileToWorldCenter(t TilePos) Vec2 {
	return Vec2{
		X: (float64(t.X)+0.5)*m.TileSize,
		Y: (float64(t.Y)+0.5)*m.TileSize,
	}
}

// If the user clicks a blocked tile, many web wuxia games "snap" to nearest walkable tile.
// This BFS finds a nearest walkable tile within maxRadius tiles.
func (m *GridMap) NearestWalkable(start TilePos, maxRadius int) (TilePos, bool) {
	if m.IsWalkable(start) {
		return start, true
	}
	type node struct {
		TilePos
		d int
	}
	seen := make(map[TilePos]bool, 256)
	q := []node{{start, 0}}
	seen[start] = true

	dirs := []TilePos{{1,0},{-1,0},{0,1},{0,-1},{1,1},{1,-1},{-1,1},{-1,-1}}
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		if cur.d > maxRadius {
			continue
		}
		if m.IsWalkable(cur.TilePos) {
			return cur.TilePos, true
		}
		for _, d := range dirs {
			n := TilePos{cur.X + d.X, cur.Y + d.Y}
			if !m.InBounds(n) || seen[n] {
				continue
			}
			seen[n] = true
			q = append(q, node{n, cur.d + 1})
		}
	}
	return TilePos{}, false
}

////////////////////////
// A* Pathfinding      //
////////////////////////

type astarNode struct {
	tile   TilePos
	g, f   float64
	parent *astarNode
	index  int // heap index
}

type priorityQueue []*astarNode

func (pq priorityQueue) Len() int { return len(pq) }
func (pq priorityQueue) Less(i, j int) bool { return pq[i].f < pq[j].f }
func (pq priorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].index, pq[j].index = i, j
}
func (pq *priorityQueue) Push(x any) {
	n := x.(*astarNode)
	n.index = len(*pq)
	*pq = append(*pq, n)
}
func (pq *priorityQueue) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	*pq = old[:n-1]
	return item
}

// Heuristic: octile distance (good for 8-direction grids).
func octile(a, b TilePos) float64 {
	dx := math.Abs(float64(a.X - b.X))
	dy := math.Abs(float64(a.Y - b.Y))
	D := 1.0
	D2 := math.Sqrt(2)
	return D*(dx+dy) + (D2-2*D)*math.Min(dx, dy)
}

// Prevent diagonal corner cutting: if moving diagonally, both adjacent cardinal tiles must be walkable.
func (m *GridMap) canStep(from, to TilePos) bool {
	if !m.IsWalkable(to) {
		return false
	}
	dx := to.X - from.X
	dy := to.Y - from.Y
	if dx != 0 && dy != 0 {
		// diagonal: require both side tiles walkable
		if !m.IsWalkable(TilePos{from.X + dx, from.Y}) {
			return false
		}
		if !m.IsWalkable(TilePos{from.X, from.Y + dy}) {
			return false
		}
	}
	return true
}

// FindPath returns a slice of tiles including start and goal.
// maxExpansions prevents worst-case CPU spikes on huge maps.
func (m *GridMap) FindPath(start, goal TilePos, maxExpansions int) ([]TilePos, error) {
	if !m.InBounds(start) || !m.InBounds(goal) {
		return nil, errors.New("start or goal out of bounds")
	}
	if !m.IsWalkable(start) {
		return nil, errors.New("start not walkable")
	}
	if !m.IsWalkable(goal) {
		return nil, errors.New("goal not walkable")
	}
	if start == goal {
		return []TilePos{start}, nil
	}

	open := &priorityQueue{}
	heap.Init(open)

	startNode := &astarNode{tile: start, g: 0, f: octile(start, goal)}
	heap.Push(open, startNode)

	// Best-known g scores; using map keeps code simple.
	// For performance, use []float64 sized W*H with +Inf init.
	gScore := map[TilePos]float64{start: 0}
	closed := map[TilePos]bool{}

	dirs := []TilePos{
		{1,0},{-1,0},{0,1},{0,-1},
		{1,1},{1,-1},{-1,1},{-1,-1},
	}

	expansions := 0
	for open.Len() > 0 {
		if maxExpansions > 0 && expansions >= maxExpansions {
			return nil, errors.New("pathfinding budget exceeded")
		}
		expansions++

		cur := heap.Pop(open).(*astarNode)
		if closed[cur.tile] {
			continue
		}
		closed[cur.tile] = true

		if cur.tile == goal {
			// Reconstruct
			var rev []TilePos
			for n := cur; n != nil; n = n.parent {
				rev = append(rev, n.tile)
			}
			// reverse
			for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
				rev[i], rev[j] = rev[j], rev[i]
			}
			return rev, nil
		}

		for _, d := range dirs {
			nxt := TilePos{cur.tile.X + d.X, cur.tile.Y + d.Y}
			if !m.InBounds(nxt) || closed[nxt] {
				continue
			}
			if !m.canStep(cur.tile, nxt) {
				continue
			}

			stepCost := 1.0
			if d.X != 0 && d.Y != 0 {
				stepCost = math.Sqrt(2)
			}
			tentativeG := cur.g + stepCost
			bestG, ok := gScore[nxt]
			if ok && tentativeG >= bestG {
				continue
			}
			gScore[nxt] = tentativeG

			node := &astarNode{
				tile:   nxt,
				g:      tentativeG,
				f:      tentativeG + octile(nxt, goal),
				parent: cur,
			}
			heap.Push(open, node)
		}
	}

	return nil, errors.New("no path found")
}

////////////////////////
// Movement Simulation  //
////////////////////////

type Player struct {
	ID    string

	Pos   Vec2    // authoritative world position
	Speed float64 // world units per second (e.g., pixels/sec)

	pathWaypoints []Vec2 // world waypoints (tile centers)
	pathIndex     int
}

func (p *Player) HasPath() bool {
	return p.pathIndex < len(p.pathWaypoints)
}

func (p *Player) ClearPath() {
	p.pathWaypoints = nil
	p.pathIndex = 0
}

// SetPath replaces current movement plan.
// You can later add smoothing/shortcutting, or LOS skipping to mimic wuxia games.
func (p *Player) SetPath(waypoints []Vec2) {
	p.pathWaypoints = waypoints
	p.pathIndex = 0
}

// Update advances player along path by dt seconds.
func (p *Player) Update(dt float64) {
	if dt <= 0 || !p.HasPath() || p.Speed <= 0 {
		return
	}
	remain := p.Speed * dt

	for remain > 1e-6 && p.HasPath() {
		target := p.pathWaypoints[p.pathIndex]
		to := target.Sub(p.Pos)
		dist := to.Len()

		if dist <= 1e-6 {
			p.pathIndex++
			continue
		}

		if dist <= remain {
			// Reach waypoint
			p.Pos = target
			remain -= dist
			p.pathIndex++
		} else {
			// Move partially toward waypoint
			dir := to.Normalize()
			p.Pos = p.Pos.Add(dir.Mul(remain))
			remain = 0
		}
	}
}

////////////////////////
// World + Server Loop  //
////////////////////////

type World struct {
	Map     *GridMap
	Players map[string]*Player
	mu      sync.RWMutex
}

func NewWorld(m *GridMap) *World {
	return &World{
		Map:     m,
		Players: make(map[string]*Player),
	}
}

// Server-authoritative "move request": validate + pathfind + set player's path.
func (w *World) RequestMove(playerID string, targetWorld Vec2) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	p, ok := w.Players[playerID]
	if !ok {
		return errors.New("player not found")
	}

	startTile := w.Map.WorldToTile(p.Pos)
	goalTile := w.Map.WorldToTile(targetWorld)

	// Snap goal to nearest walkable tile if blocked (common wuxia behavior)
	if !w.Map.IsWalkable(goalTile) {
		if snapped, ok := w.Map.NearestWalkable(goalTile, 6); ok {
			goalTile = snapped
		} else {
			return errors.New("target is blocked and no nearby walkable tile")
		}
	}

	tiles, err := w.Map.FindPath(startTile, goalTile, 20_000)
	if err != nil {
		return err
	}

	// Convert to world waypoints (tile centers).
	// Often you skip the first tile because it equals the player's current tile.
	waypoints := make([]Vec2, 0, len(tiles))
	for i, t := range tiles {
		if i == 0 {
			continue
		}
		waypoints = append(waypoints, w.Map.TileToWorldCenter(t))
	}

	p.SetPath(waypoints)
	return nil
}

// Tick updates all players (authoritative movement).
func (w *World) Tick(dt float64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.Players {
		p.Update(dt)
	}
}

////////////////////////
// Minimal HTTP Demo    //
////////////////////////

// In real games you likely use WebSocket messages like:
// { "type":"move", "x":1234, "y":567 }
// But here is an HTTP example for clarity.

type moveReq struct {
	PlayerID string  `json:"playerId"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

type moveResp struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func main() {
	// Example map: 80x60 tiles, tileSize=32px.
	// Walkable default true, then carve some obstacles.
	m := &GridMap{
		W:        80,
		H:        60,
		TileSize: 32,
		Walkable: make([]bool, 80*60),
	}
	for i := range m.Walkable {
		m.Walkable[i] = true
	}
	// Example obstacles: a wall line
	for x := 10; x < 70; x++ {
		m.Walkable[m.idx(x, 25)] = false
	}

	world := NewWorld(m)
	world.Players["p1"] = &Player{
		ID:    "p1",
		Pos:   Vec2{X: 5 * 32, Y: 5 * 32},
		Speed: 180, // px/sec
	}

	// Server tick loop (20 TPS like many web games)
	go func() {
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		last := time.Now()
		for range ticker.C {
			now := time.Now()
			dt := now.Sub(last).Seconds()
			last = now
			world.Tick(dt)
		}
	}()

	http.HandleFunc("/move", func(w http.ResponseWriter, r *http.Request) {
		var req moveReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			_ = json.NewEncoder(w).Encode(moveResp{OK: false, Error: "bad json"})
			return
		}
		if req.PlayerID == "" {
			_ = json.NewEncoder(w).Encode(moveResp{OK: false, Error: "missing playerId"})
			return
		}
		err := world.RequestMove(req.PlayerID, Vec2{X: req.X, Y: req.Y})
		if err != nil {
			_ = json.NewEncoder(w).Encode(moveResp{OK: false, Error: err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(moveResp{OK: true})
	})

	// Optional: endpoint to inspect current player pos (debug)
	http.HandleFunc("/pos", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("playerId")
		world.mu.RLock()
		p := world.Players[id]
		world.mu.RUnlock()
		if p == nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "player not found"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "x": p.Pos.X, "y": p.Pos.Y})
	})

	log.Println("listening on :8080 (POST /move, GET /pos?playerId=p1)")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
