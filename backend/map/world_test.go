package gamemap

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Purpose: Verify a normal authoritative tick updates player state, tile occupancy, and snapshot metadata.
func TestAuthoritativeWorld_TickUpdatesPlayers(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{"....."})
	w, err := NewAuthoritativeWorld(g, AuthoritativeWorldConfig{
		DefaultSpeed:  1,
		DefaultRadius: 0.1,
	})
	require.NoError(t, err)

	state, err := w.AddPlayer("p1", Vec2{X: 0.5, Y: 0.5})
	require.NoError(t, err)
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

// Purpose: Ensure multiple players can end a tick on the same tile for smoother movement.
func TestAuthoritativeWorld_AllowsSharedTileAfterMovement(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{"..."})
	w, err := NewAuthoritativeWorld(g, AuthoritativeWorldConfig{
		DefaultSpeed:               1,
		DefaultRadius:              0.1,
		SnapSpawnToNearestWalkable: true,
	})
	require.NoError(t, err)

	_, err = w.AddPlayer("a", Vec2{X: 0.5, Y: 0.5})
	require.NoError(t, err)
	_, err = w.AddPlayer("b", Vec2{X: 2.5, Y: 0.5})
	require.NoError(t, err)

	require.NoError(t, w.SetPlayerInput("a", InRight))
	require.NoError(t, w.SetPlayerInput("b", InLeft))

	res := w.Tick(1.0)
	require.Len(t, res.Updates, 2)

	a := findTickUpdate(t, res.Updates, "a")
	b := findTickUpdate(t, res.Updates, "b")

	assert.Equal(t, TilePos{X: 1, Y: 0}, a.Tile)
	assert.False(t, a.BlockedByPlayer)
	assert.True(t, a.EnteredNewTile)

	assert.Equal(t, TilePos{X: 1, Y: 0}, b.Tile)
	assert.False(t, b.BlockedByPlayer)
	assert.True(t, b.EnteredNewTile)

	bState, ok := w.GetPlayer("b")
	require.True(t, ok)
	assert.False(t, bState.LastBlockedByPeer)
	assert.Equal(t, TilePos{X: 1, Y: 0}, bState.Tile)

	snap := w.Snapshot()
	require.Len(t, snap.Occupancy, 1)
	assert.Equal(t, TilePos{X: 1, Y: 0}, snap.Occupancy[0].Tile)
	assert.Equal(t, []string{"a", "b"}, snap.Occupancy[0].PlayerIDs)
}

// Purpose: Confirm blocked spawn requests can be snapped to a nearby walkable tile center.
func TestAuthoritativeWorld_AddPlayerSnapsBlockedSpawn(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{".#."})
	w, err := NewAuthoritativeWorld(g, AuthoritativeWorldConfig{
		DefaultSpeed:               1,
		DefaultRadius:              0.1,
		SnapSpawnToNearestWalkable: true,
		SpawnSnapRadius:            4,
	})
	require.NoError(t, err)

	p, err := w.AddPlayer("trainer", Vec2{X: 1.5, Y: 0.5}) // blocked center tile
	require.NoError(t, err)

	// BFS in Grid.NearestWalkable checks right before left.
	assert.Equal(t, TilePos{X: 2, Y: 0}, p.Tile)
	assert.InDelta(t, 2.5, p.Pos.X, 1e-9)
	assert.InDelta(t, 0.5, p.Pos.Y, 1e-9)
}

// Purpose: Confirm blocked spawns are rejected when spawn snapping is disabled.
func TestAuthoritativeWorld_AddPlayerBlockedSpawnWithoutSnapFails(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{".#."})
	w, err := NewAuthoritativeWorld(g, AuthoritativeWorldConfig{
		DefaultSpeed:  1,
		DefaultRadius: 0.1,
	})
	require.NoError(t, err)

	_, err = w.AddPlayer("trainer", Vec2{X: 1.5, Y: 0.5})
	require.Error(t, err)
}

// Purpose: Cover world/player lifecycle APIs and validation for common server-side failure paths.
func TestAuthoritativeWorld_PlayerLifecycleAndValidation(t *testing.T) {
	t.Parallel()

	_, err := NewAuthoritativeWorld(nil, AuthoritativeWorldConfig{})
	require.Error(t, err)

	g := mustGridFromASCII(t, []string{"...."})
	w, err := NewAuthoritativeWorld(g, AuthoritativeWorldConfig{
		DefaultSpeed:  1,
		DefaultRadius: 0.1,
	})
	require.NoError(t, err)

	_, err = w.AddPlayer("", Vec2{X: 0.5, Y: 0.5})
	require.Error(t, err)

	p, err := w.AddPlayerAtTile("p1", TilePos{X: 2, Y: 0})
	require.NoError(t, err)
	assert.Equal(t, TilePos{X: 2, Y: 0}, p.Tile)
	assert.InDelta(t, 2.5, p.Pos.X, 1e-9)

	_, err = w.AddPlayer("p1", Vec2{X: 1.5, Y: 0.5})
	require.Error(t, err)

	err = w.SetPlayerInput("missing", InUp)
	require.Error(t, err)

	err = w.SetPlayerMovementParams("missing", 2, 0.2)
	require.Error(t, err)
	err = w.SetPlayerMovementParams("p1", 0, 0.2)
	require.Error(t, err)
	err = w.SetPlayerMovementParams("p1", 2, -0.1)
	require.Error(t, err)
	err = w.SetPlayerMovementParams("p1", 2, 0.2)
	require.NoError(t, err)

	got, ok := w.GetPlayer("p1")
	require.True(t, ok)
	assert.Equal(t, 2.0, got.Speed)
	assert.Equal(t, 0.2, got.Radius)

	assert.False(t, w.RemovePlayer("missing"))
	assert.True(t, w.RemovePlayer("p1"))
	assert.False(t, w.RemovePlayer("p1"))

	_, ok = w.GetPlayer("p1")
	assert.False(t, ok)
}

// Purpose: Verify negative dt is clamped to zero and outputs remain deterministically ordered.
func TestAuthoritativeWorld_TickNegativeDTClampsAndOrders(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		"..",
		"..",
	})
	w, err := NewAuthoritativeWorld(g, AuthoritativeWorldConfig{
		DefaultSpeed:  1,
		DefaultRadius: 0.1,
	})
	require.NoError(t, err)

	_, err = w.AddPlayer("b", Vec2{X: 1.5, Y: 0.5}) // tile (1,0)
	require.NoError(t, err)
	_, err = w.AddPlayer("a", Vec2{X: 0.5, Y: 1.5}) // tile (0,1)
	require.NoError(t, err)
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

// Purpose: Ensure multiple players can spawn on the same tile.
func TestAuthoritativeWorld_AllowsSharedTileOnSpawn(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{"...."})
	w, err := NewAuthoritativeWorld(g, AuthoritativeWorldConfig{
		DefaultSpeed:  1,
		DefaultRadius: 0.1,
	})
	require.NoError(t, err)

	_, err = w.AddPlayer("a", Vec2{X: 0.5, Y: 0.5})
	require.NoError(t, err)
	_, err = w.AddPlayer("b", Vec2{X: 0.6, Y: 0.5}) // same tile as "a"
	require.NoError(t, err)

	snap := w.Snapshot()
	require.Len(t, snap.Occupancy, 1)
	assert.Equal(t, TilePos{X: 0, Y: 0}, snap.Occupancy[0].Tile)
	assert.Equal(t, []string{"a", "b"}, snap.Occupancy[0].PlayerIDs)
}

// Purpose: Ensure connect/disconnect lifecycle uses map spawn and updates occupancy.
func TestAuthoritativeWorld_ConnectDisconnect_UsesMapSpawn(t *testing.T) {
	t.Parallel()

	m, err := BuildPokemonMapFromASCII("arena", []string{
		"###",
		"#S#",
		"###",
	}, 1)
	require.NoError(t, err)

	w, err := NewAuthoritativeWorldFromMap(m, AuthoritativeWorldConfig{
		DefaultSpeed:  1,
		DefaultRadius: 0.1,
	})
	require.NoError(t, err)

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

// Purpose: Ensure connect uses the nearest walkable tile when map spawn metadata is unavailable.
func TestAuthoritativeWorld_ConnectPlayer_UsesNearestWalkableWithoutMap(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		"#.",
		"##",
	})
	w, err := NewAuthoritativeWorld(g, AuthoritativeWorldConfig{
		DefaultSpeed:  1,
		DefaultRadius: 0.1,
	})
	require.NoError(t, err)

	p, err := w.ConnectPlayer("p1")
	require.NoError(t, err)
	assert.Equal(t, TilePos{X: 1, Y: 0}, p.Tile)
}

// Purpose: Ensure connect fails when no walkable spawn exists.
func TestAuthoritativeWorld_ConnectPlayer_FailsWithoutWalkableSpawn(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		"##",
		"##",
	})
	w, err := NewAuthoritativeWorld(g, AuthoritativeWorldConfig{
		DefaultSpeed:  1,
		DefaultRadius: 0.1,
	})
	require.NoError(t, err)

	_, err = w.ConnectPlayer("p1")
	require.Error(t, err)
}

// Purpose: Cover the fixed-ticker helper's non-positive interval guard behavior.
func TestAuthoritativeWorld_Run_NonPositiveIntervalReturnsClosedChannel(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{"."})
	w, err := NewAuthoritativeWorld(g, AuthoritativeWorldConfig{
		DefaultSpeed:  1,
		DefaultRadius: 0.1,
	})
	require.NoError(t, err)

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
