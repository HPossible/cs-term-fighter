package gamemap

import (
	"context"
	"math/rand"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test organization for TAs:
// 1. Single-tick movement and collision semantics.
// 2. Lifecycle and spawn validation.
// 3. Ordering, determinism, and concurrency behavior.

// Purpose: Verify the baseline authoritative tick path for one moving player.
// Setup: Build a one-row walkable world and place one player at tile (0,0).
// Inputs: Hold InRight and advance the world by one tick.
// Oracle: The player moves exactly one tile, tick metadata increments, and the snapshot matches the new position.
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

// Purpose: Ensure movement remains discrete even when dt is very large.
// Setup: Build a six-tile walkable row and place one player at the left edge.
// Inputs: Hold InRight and call Tick(5.0).
// Oracle: The player still moves only one tile because the world is tile-based, not continuous.
func TestAuthoritativeWorld_DiscreteMovement_OneTilePerTick(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{"......"})

	addPlayerAtTile(t, w, "p1", TilePos{X: 0, Y: 0})
	require.NoError(t, w.SetPlayerInput("p1", InRight))

	res := w.Tick(5.0)
	require.Len(t, res.Updates, 1)
	assert.Equal(t, TilePos{X: 1, Y: 0}, res.Updates[0].Tile)
}

// Purpose: Validate same-tick collision resolution when two players contest adjacent space.
// Setup: Place player A at (0,0) and player B at (2,0) on a three-tile row.
// Inputs: A moves right and B moves left during the same authoritative tick.
// Oracle: A claims the center tile first by deterministic ID order, B is blocked at its original tile, and occupancy stays collision-free.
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

// Purpose: Exercise concurrent input submission while preserving deterministic next-tick resolution.
// Setup: Build a 3x5 world with five players and one wall in the middle lane.
// Inputs: Submit five player inputs concurrently, then execute one tick.
// Oracle: The resulting player tiles and occupancy map match the exact expected layout.
func TestAuthoritativeWorld_ConcurrentFivePlayers_NextTickMatchesExpectedMap(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{
		".....",
		"..#..",
		".....",
	})

	addPlayerAtTile(t, w, "p1", TilePos{X: 0, Y: 0})
	addPlayerAtTile(t, w, "p2", TilePos{X: 2, Y: 0})
	addPlayerAtTile(t, w, "p3", TilePos{X: 0, Y: 1})
	addPlayerAtTile(t, w, "p4", TilePos{X: 2, Y: 2})
	addPlayerAtTile(t, w, "p5", TilePos{X: 4, Y: 2})

	inputs := map[string]InputMask{
		"p1": InRight, // moves into (1,0)
		"p2": InLeft,  // conflicts for (1,0), blocked by p1
		"p3": InUp,    // moves into vacated (0,0)
		"p4": InUp,    // blocked by terrain wall at (2,1)
		"p5": InLeft,  // moves to (3,2)
	}

	type inputResult struct {
		id  string
		err error
	}
	results := make(chan inputResult, len(inputs))
	start := make(chan struct{})

	var wg sync.WaitGroup
	wg.Add(len(inputs))
	for id, input := range inputs {
		id := id
		input := input
		go func() {
			defer wg.Done()
			<-start
			results <- inputResult{id: id, err: w.SetPlayerInput(id, input)}
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	for result := range results {
		require.NoErrorf(t, result.err, "set input failed for %s", result.id)
	}

	res := w.Tick(1.0)
	require.Equal(t, uint64(1), res.Tick)
	require.Len(t, res.Updates, 5)

	p2 := findTickUpdate(t, res.Updates, "p2")
	assert.True(t, p2.BlockedByPlayer)
	assert.Equal(t, TilePos{X: 2, Y: 0}, p2.Tile)

	p4 := findTickUpdate(t, res.Updates, "p4")
	assert.True(t, p4.HitTerrain)
	assert.Equal(t, TilePos{X: 2, Y: 2}, p4.Tile)

	wantTiles := map[string]TilePos{
		"p1": {X: 1, Y: 0},
		"p2": {X: 2, Y: 0},
		"p3": {X: 0, Y: 0},
		"p4": {X: 2, Y: 2},
		"p5": {X: 3, Y: 2},
	}

	gotByID := make(map[string]PlayerState, len(res.Snapshot.Players))
	for _, p := range res.Snapshot.Players {
		gotByID[p.ID] = p
	}

	require.Len(t, gotByID, len(wantTiles))
	for id, want := range wantTiles {
		got, ok := gotByID[id]
		require.Truef(t, ok, "missing player %q in snapshot", id)
		assert.Equalf(t, want, got.Tile, "unexpected tile for %s", id)
	}

	wantOccupancy := map[TilePos]string{
		{X: 0, Y: 0}: "p3",
		{X: 1, Y: 0}: "p1",
		{X: 2, Y: 0}: "p2",
		{X: 2, Y: 2}: "p4",
		{X: 3, Y: 2}: "p5",
	}

	gotOccupancy := make(map[TilePos]string, len(res.Snapshot.Occupancy))
	for _, occ := range res.Snapshot.Occupancy {
		require.Len(t, occ.PlayerIDs, 1)
		gotOccupancy[occ.Tile] = occ.PlayerIDs[0]
	}
	assert.Equal(t, wantOccupancy, gotOccupancy)
}

// Purpose: Cover lifecycle API validation for creation, duplicate IDs, missing players, and removals.
// Setup: Build a small open world and issue a sequence of valid and invalid player operations.
// Inputs: Invalid world dimensions, empty ID, duplicate ID, missing player input, and repeated removal.
// Oracle: Invalid operations return errors, valid operations succeed, and repeated removals remain idempotent.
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

// Purpose: Validate explicit tile spawn rules enforced by AddPlayerAtTile.
// Setup: Build a 2x2 world containing one blocked tile and one initially free spawn tile.
// Inputs: Valid spawn, blocked spawn, out-of-bounds spawn, and occupied spawn.
// Oracle: Only the legal spawn succeeds; each invalid request returns the appropriate error.
func TestAuthoritativeWorld_AddPlayerAtTile_ValidationAndPlacement(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{
		"..",
		"#.",
	})

	p, err := w.AddPlayerAtTile("p1", TilePos{X: 1, Y: 1})
	require.NoError(t, err)
	assert.Equal(t, TilePos{X: 1, Y: 1}, p.Tile)

	_, err = w.AddPlayerAtTile("p2", TilePos{X: 0, Y: 1})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "spawn tile not walkable")

	_, err = w.AddPlayerAtTile("p3", TilePos{X: -1, Y: 0})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "spawn tile out of bounds")

	_, err = w.AddPlayerAtTile("p4", TilePos{X: 1, Y: 1})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tile already occupied")
}

// Purpose: Verify negative dt handling and deterministic output ordering.
// Setup: Build a 2x2 world with players inserted in reverse alphabetical order.
// Inputs: Set held inputs, then call Tick(-1).
// Oracle: dt is clamped to zero, no movement occurs, and both updates and snapshots are still sorted deterministically.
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
	assert.False(t, res.Updates[0].EnteredNewTile)
	assert.Equal(t, "b", res.Updates[1].ID)
	assert.False(t, res.Updates[1].EnteredNewTile)

	require.Len(t, res.Snapshot.Players, 2)
	assert.Equal(t, "a", res.Snapshot.Players[0].ID)
	assert.Equal(t, "b", res.Snapshot.Players[1].ID)

	require.Len(t, res.Snapshot.Occupancy, 2)
	assert.Equal(t, TilePos{X: 1, Y: 0}, res.Snapshot.Occupancy[0].Tile) // Y-major order
	assert.Equal(t, TilePos{X: 0, Y: 1}, res.Snapshot.Occupancy[1].Tile)
}

// Purpose: Ensure ConnectPlayer and DisconnectPlayer update occupancy correctly when spawn options are constrained.
// Setup: Build a map with exactly one walkable tile.
// Inputs: Connect one player, attempt a duplicate connect, then disconnect twice.
// Oracle: The first connect succeeds, the duplicate connect fails, and disconnect clears both players and occupancy.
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

// Purpose: Confirm that random spawn selection is not tied to the legacy S marker.
// Setup: Build the row "S..." and seed the world RNG.
// Inputs: Call ConnectPlayer once.
// Oracle: The player spawns on the RNG-selected walkable tile, not on a hard-coded spawn marker.
func TestAuthoritativeWorld_ConnectPlayer_UsesRandomWalkableSpawn(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{"S..."})

	// Seeded RNG gives deterministic non-zero index here.
	w.rng = rand.New(rand.NewSource(0))

	p, err := w.ConnectPlayer("p1")
	require.NoError(t, err)
	assert.Equal(t, TilePos{X: 2, Y: 0}, p.Tile)
}

// Purpose: Verify spawn selection when only one legal walkable tile exists.
// Setup: Build a 2x2 map with a single walkable tile.
// Inputs: Call ConnectPlayer once.
// Oracle: The player is spawned on the only legal tile.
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

// Purpose: Verify random spawn failure when all walkable tiles are already occupied.
// Setup: Build a 1x1 walkable world and occupy its only tile.
// Inputs: Connect a second player.
// Oracle: The second connect attempt returns an error.
func TestAuthoritativeWorld_ConnectPlayer_FailsWhenNoFreeWalkableSpawn(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{"."})

	_, err := w.ConnectPlayer("p1")
	require.NoError(t, err)

	_, err = w.ConnectPlayer("p2")
	require.Error(t, err)
}

// Purpose: Verify random spawn failure when the map contains no walkable tiles at all.
// Setup: Build an all-wall 2x2 world.
// Inputs: Call ConnectPlayer.
// Oracle: ConnectPlayer returns an error because no legal spawn exists.
func TestAuthoritativeWorld_ConnectPlayer_FailsWithoutWalkableSpawn(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{
		"##",
		"##",
	})
	_, err := w.ConnectPlayer("p1")
	require.Error(t, err)
}

// Purpose: Cover the Run helper's guard behavior for non-positive tick intervals.
// Setup: Build a trivial one-tile world.
// Inputs: Call Run with interval 0.
// Oracle: The returned channel is closed immediately instead of starting a goroutine.
func TestAuthoritativeWorld_Run_NonPositiveIntervalReturnsClosedChannel(t *testing.T) {
	t.Parallel()

	w := newWorldFromASCII(t, []string{"."})

	ch := w.Run(context.Background(), 0)
	_, ok := <-ch
	assert.False(t, ok)
}

// Helper purpose: Keep failures readable when looking up one player's tick result by ID.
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

// Helper purpose: Build a small test world directly from ASCII rows for world simulation tests.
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
			switch rows[y][x] {
			case '.', 'S':
				grid.SetWalkable(tile, true)
				w.stationary.Tiles[y][x] = TilePath
			case '#':
				grid.SetWalkable(tile, false)
				w.stationary.Tiles[y][x] = TileWall
			default:
				t.Fatalf("unsupported test char %q at (%d,%d)", rows[y][x], x, y)
			}
		}
	}
	return w
}

// Helper purpose: Insert a player directly into dynamic state when the test needs exact tile control.
func addPlayerAtTile(t *testing.T, w *AuthoritativeWorld, id string, tile TilePos) PlayerState {
	t.Helper()

	w.mu.Lock()
	defer w.mu.Unlock()

	require.True(t, w.stationary.IsWalkable(tile), "tile must be walkable for test setup")

	state, err := w.dynamic.AddPlayer(id, tile)
	require.NoError(t, err)
	return state
}
