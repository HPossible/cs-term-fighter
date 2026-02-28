package gamemap

import (
	"context"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Purpose: Verify a normal authoritative tick updates player state, tile occupancy, and snapshot metadata.
func TestAuthoritativeWorld_TickUpdatesPlayers(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{"....."})

	state := addPlayerAtTile(t, w, "p1", TilePos{X: 0, Y: 0})
	assert.Equal(t, TilePos{X: 0, Y: 0}, state.Tile)

	require.NoError(t, w.SetPlayerInput("p1", InRight))

	res := w.Tick(0.7)
	require.Equal(t, uint64(1), res.Tick)
	require.Len(t, res.Updates, 1)

	u := res.Updates[0]
	assert.Equal(t, "p1", u.ID)
	assert.Equal(t, TilePos{X: 0, Y: 0}, u.PrevTile)
	assert.Equal(t, TilePos{X: 1, Y: 0}, u.Tile)
	assert.True(t, u.EnteredNewTile)
	assert.False(t, u.HitTerrain)
	assert.False(t, u.BlockedByPlayer)
	assert.Greater(t, u.Pos.X, u.PrevPos.X)

	p1, ok := w.GetPlayer("p1")
	require.True(t, ok)
	assert.Equal(t, TilePos{X: 1, Y: 0}, p1.Tile)
	assert.Equal(t, InRight, p1.Input)
	assert.True(t, p1.LastEnteredTile)
	assert.Equal(t, uint64(1), p1.LastTick)

	snap := w.Snapshot()
	require.Len(t, snap.Players, 1)
	require.Len(t, snap.Occupancy, 1)
	assert.Equal(t, TilePos{X: 1, Y: 0}, snap.Occupancy[0].Tile)
	assert.Equal(t, []string{"p1"}, snap.Occupancy[0].PlayerIDs)
}

// Purpose: Ensure movement is discrete (max one tile step per tick) regardless of dt.
func TestAuthoritativeWorld_DiscreteMovement_OneTilePerTick(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{"......"})

	addPlayerAtTile(t, w, "p1", TilePos{X: 0, Y: 0})
	require.NoError(t, w.SetPlayerInput("p1", InRight))

	res := w.Tick(5.0)
	require.Len(t, res.Updates, 1)
	assert.Equal(t, TilePos{X: 1, Y: 0}, res.Updates[0].Tile)
}

// Purpose: Ensure a move into an occupied tile is blocked.
func TestAuthoritativeWorld_BlocksMoveIntoOccupiedTile(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{"..."})

	addPlayerAtTile(t, w, "a", TilePos{X: 0, Y: 0})
	addPlayerAtTile(t, w, "b", TilePos{X: 2, Y: 0})

	require.NoError(t, w.SetPlayerInput("a", InRight))
	require.NoError(t, w.SetPlayerInput("b", InLeft))

	res := w.Tick(1.0)
	require.Len(t, res.Updates, 2)

	a := findTickUpdate(t, res.Updates, "a")
	b := findTickUpdate(t, res.Updates, "b")

	assert.Equal(t, TilePos{X: 1, Y: 0}, a.Tile)
	assert.False(t, a.BlockedByPlayer)
	assert.True(t, a.EnteredNewTile)

	assert.Equal(t, TilePos{X: 2, Y: 0}, b.Tile)
	assert.True(t, b.BlockedByPlayer)
	assert.False(t, b.EnteredNewTile)

	bState, ok := w.GetPlayer("b")
	require.True(t, ok)
	assert.True(t, bState.LastBlockedByPeer)
	assert.Equal(t, TilePos{X: 2, Y: 0}, bState.Tile)

	snap := w.Snapshot()
	require.Len(t, snap.Occupancy, 2)
	assert.Equal(t, TilePos{X: 1, Y: 0}, snap.Occupancy[0].Tile)
	assert.Equal(t, []string{"a"}, snap.Occupancy[0].PlayerIDs)
	assert.Equal(t, TilePos{X: 2, Y: 0}, snap.Occupancy[1].Tile)
	assert.Equal(t, []string{"b"}, snap.Occupancy[1].PlayerIDs)
}

// Purpose: Cover world/player lifecycle APIs and validation for common server-side failure paths.
func TestAuthoritativeWorld_PlayerLifecycleAndValidation(t *testing.T) {
	t.Parallel()

	_, err := NewAuthoritativeWorld("bad", 0, 1, 1, false, AuthoritativeWorldConfig{})
	require.Error(t, err)

	w := newWorldFromASCII(t, []string{"...."})

	_, err = w.AddPlayer("")
	require.Error(t, err)

	p, err := w.AddPlayer("p1")
	require.NoError(t, err)
	assert.True(t, w.Grid().IsWalkable(p.Tile))

	_, err = w.AddPlayer("p1")
	require.Error(t, err)

	err = w.SetPlayerInput("missing", InUp)
	require.Error(t, err)

	got, ok := w.GetPlayer("p1")
	require.True(t, ok)
	assert.Equal(t, p.Tile, got.Tile)

	assert.False(t, w.RemovePlayer("missing"))
	assert.True(t, w.RemovePlayer("p1"))
	assert.False(t, w.RemovePlayer("p1"))

	_, ok = w.GetPlayer("p1")
	assert.False(t, ok)
}

// Purpose: Verify negative dt is clamped to zero and outputs remain deterministically ordered.
func TestAuthoritativeWorld_TickNegativeDTClampsAndOrders(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{
		"..",
		"..",
	})

	addPlayerAtTile(t, w, "b", TilePos{X: 1, Y: 0})
	addPlayerAtTile(t, w, "a", TilePos{X: 0, Y: 1})

	require.NoError(t, w.SetPlayerInput("a", InUp|InRight))
	require.NoError(t, w.SetPlayerInput("b", InLeft))

	res := w.Tick(-1)
	assert.Equal(t, 0.0, res.DT)
	assert.Equal(t, uint64(1), res.Tick)
	require.Len(t, res.Updates, 2)

	assert.Equal(t, "a", res.Updates[0].ID)
	assert.Equal(t, res.Updates[0].PrevPos, res.Updates[0].Pos)
	assert.False(t, res.Updates[0].EnteredNewTile)
	assert.Equal(t, "b", res.Updates[1].ID)
	assert.Equal(t, res.Updates[1].PrevPos, res.Updates[1].Pos)
	assert.False(t, res.Updates[1].EnteredNewTile)

	require.Len(t, res.Snapshot.Players, 2)
	assert.Equal(t, "a", res.Snapshot.Players[0].ID)
	assert.Equal(t, "b", res.Snapshot.Players[1].ID)

	require.Len(t, res.Snapshot.Occupancy, 2)
	assert.Equal(t, TilePos{X: 1, Y: 0}, res.Snapshot.Occupancy[0].Tile) // Y-major order
	assert.Equal(t, TilePos{X: 0, Y: 1}, res.Snapshot.Occupancy[1].Tile)
}

// Purpose: Ensure connect/disconnect lifecycle updates occupancy correctly when only one spawn tile is available.
func TestAuthoritativeWorld_ConnectDisconnect_TracksOccupancy(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{
		"###",
		"#S#",
		"###",
	})

	p, err := w.ConnectPlayer("p1")
	require.NoError(t, err)
	assert.Equal(t, TilePos{X: 1, Y: 1}, p.Tile)

	_, err = w.ConnectPlayer("p1")
	require.Error(t, err)

	snap := w.Snapshot()
	require.Len(t, snap.Players, 1)
	require.Len(t, snap.Occupancy, 1)
	assert.Equal(t, []string{"p1"}, snap.Occupancy[0].PlayerIDs)

	assert.True(t, w.DisconnectPlayer("p1"))
	assert.False(t, w.DisconnectPlayer("p1"))

	_, ok := w.GetPlayer("p1")
	assert.False(t, ok)
	after := w.Snapshot()
	assert.Empty(t, after.Players)
	assert.Empty(t, after.Occupancy)
}

// Purpose: Ensure add/connect chooses random walkable tiles instead of fixed map spawn metadata.
func TestAuthoritativeWorld_ConnectPlayer_UsesRandomWalkableSpawn(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{"S..."})

	// Seeded RNG gives deterministic non-zero index here.
	w.rng = rand.New(rand.NewSource(0))

	p, err := w.ConnectPlayer("p1")
	require.NoError(t, err)
	assert.Equal(t, TilePos{X: 2, Y: 0}, p.Tile)
}

// Purpose: Ensure connect uses the only available walkable tile when choices are constrained.
func TestAuthoritativeWorld_ConnectPlayer_UsesOnlyWalkableTileWhenConstrained(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{
		"#.",
		"##",
	})

	p, err := w.ConnectPlayer("p1")
	require.NoError(t, err)
	assert.Equal(t, TilePos{X: 1, Y: 0}, p.Tile)
}

// Purpose: Ensure connect fails when every walkable tile is already occupied.
func TestAuthoritativeWorld_ConnectPlayer_FailsWhenNoFreeWalkableSpawn(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{"."})

	_, err := w.ConnectPlayer("p1")
	require.NoError(t, err)

	_, err = w.ConnectPlayer("p2")
	require.Error(t, err)
}

// Purpose: Ensure connect fails when no walkable spawn exists.
func TestAuthoritativeWorld_ConnectPlayer_FailsWithoutWalkableSpawn(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{
		"##",
		"##",
	})
	_, err := w.ConnectPlayer("p1")
	require.Error(t, err)
}

// Purpose: Cover the fixed-ticker helper's non-positive interval guard behavior.
func TestAuthoritativeWorld_Run_NonPositiveIntervalReturnsClosedChannel(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{"."})

	ch := w.Run(context.Background(), 0)
	_, ok := <-ch
	assert.False(t, ok)
}

// Purpose: Keep helper failures readable when asserting per-player tick results.
func findTickUpdate(t *testing.T, updates []PlayerTickUpdate, id string) PlayerTickUpdate {
	t.Helper()
	for _, u := range updates {
		if u.ID == id {
			return u
		}
	}
	t.Fatalf("missing update for player %q", id)
	return PlayerTickUpdate{}
}

func newWorldFromASCII(t *testing.T, rows []string) *AuthoritativeWorld {
	t.Helper()
	require.NotEmpty(t, rows)

	width := len(rows[0])
	for i := 1; i < len(rows); i++ {
		require.Equal(t, width, len(rows[i]), "inconsistent row width at row %d", i)
	}

	w, err := NewAuthoritativeWorld("test", width, len(rows), 1, false, AuthoritativeWorldConfig{})
	require.NoError(t, err)

	grid := w.Grid()
	for y := 0; y < len(rows); y++ {
		for x := 0; x < width; x++ {
			tile := TilePos{X: x, Y: y}
			i := y*width + x
			switch rows[y][x] {
			case '.', 'S':
				grid.SetWalkable(tile, true)
				w.stationary.Tiles[i] = TilePath
			case '#':
				grid.SetWalkable(tile, false)
				w.stationary.Tiles[i] = TileWall
			default:
				t.Fatalf("unsupported test char %q at (%d,%d)", rows[y][x], x, y)
			}
		}
	}
	return w
}

func addPlayerAtTile(t *testing.T, w *AuthoritativeWorld, id string, tile TilePos) PlayerState {
	t.Helper()

	w.mu.Lock()
	defer w.mu.Unlock()

	require.True(t, w.stationary.Grid.IsWalkable(tile), "tile must be walkable for test setup")
	state, err := w.dynamic.AddPlayer(id, w.stationary.Grid.TileCenter(tile), w.tileOfLocked)
	require.NoError(t, err)
	return state
}
