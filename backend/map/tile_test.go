package gamemap

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Purpose: Verify TileAt returns correct tile kinds for in-bounds coordinates and rejects out-of-bounds lookups.
func TestMapDef_TileAt_InBoundsAndOutOfBounds(t *testing.T) {
	t.Parallel()

	m, err := BuildPokemonMapFromASCII("tile_at", []string{
		"S#",
		"G~",
	}, 1)
	require.NoError(t, err)

	kind, ok := m.TileAt(TilePos{X: 0, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TilePath, kind) // 'S' is stored as path

	kind, ok = m.TileAt(TilePos{X: 1, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TileWall, kind)

	kind, ok = m.TileAt(TilePos{X: 0, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TileGrass, kind)

	kind, ok = m.TileAt(TilePos{X: 1, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TileWater, kind)

	_, ok = m.TileAt(TilePos{X: -1, Y: 0})
	assert.False(t, ok)
	_, ok = m.TileAt(TilePos{X: 2, Y: 1})
	assert.False(t, ok)
}

// Purpose: Ensure ASCII builder maps tile symbols to both tile kinds and walkability correctly.
func TestBuildPokemonMapFromASCII_ParsesKindsWalkabilityAndSpawn(t *testing.T) {
	t.Parallel()

	m, err := BuildPokemonMapFromASCII("example", []string{
		"S.G",
		"#~H",
		"..D",
	}, 32)
	require.NoError(t, err)

	assert.Equal(t, "example", m.Name)
	require.NotNil(t, m.Grid)
	assert.Equal(t, 3, m.Grid.W)
	assert.Equal(t, 3, m.Grid.H)
	assert.Equal(t, TilePos{X: 0, Y: 0}, m.PlayerSpawn)
	require.Len(t, m.Tiles, 9)
	require.NotNil(t, m.Encounters)
	assert.Empty(t, m.Encounters)

	type expect struct {
		pos      TilePos
		kind     TileKind
		walkable bool
	}
	cases := []expect{
		{TilePos{X: 0, Y: 0}, TilePath, true},      // S
		{TilePos{X: 1, Y: 0}, TilePath, true},      // .
		{TilePos{X: 2, Y: 0}, TileGrass, true},     // G
		{TilePos{X: 0, Y: 1}, TileWall, false},     // #
		{TilePos{X: 1, Y: 1}, TileWater, false},    // ~
		{TilePos{X: 2, Y: 1}, TileHouseFloor, true}, // H
		{TilePos{X: 2, Y: 2}, TileDoor, true},      // D
	}

	for _, tc := range cases {
		kind, ok := m.TileAt(tc.pos)
		require.True(t, ok, "TileAt(%v) should be in bounds", tc.pos)
		assert.Equal(t, tc.kind, kind, "unexpected tile kind at %v", tc.pos)
		assert.Equal(t, tc.walkable, m.Grid.IsWalkable(tc.pos), "unexpected walkability at %v", tc.pos)
	}
}

// Purpose: Verify missing spawn markers fall back to the nearest walkable tile from the default spawn candidate.
func TestBuildPokemonMapFromASCII_NoSpawnSnapsToNearestWalkable(t *testing.T) {
	t.Parallel()

	m, err := BuildPokemonMapFromASCII("no_spawn", []string{
		"###",
		"##.",
		"###",
	}, 1)
	require.NoError(t, err)

	// Default fallback is (1,1), which is blocked here; nearest walkable is to the right at (2,1).
	assert.Equal(t, TilePos{X: 2, Y: 1}, m.PlayerSpawn)
	assert.True(t, m.Grid.IsWalkable(m.PlayerSpawn))
}

// Purpose: Cover tiny maps where the default fallback spawn starts out-of-bounds but BFS still finds a walkable tile.
func TestBuildPokemonMapFromASCII_TinyMapFallbackSpawnFromOutOfBounds(t *testing.T) {
	t.Parallel()

	m, err := BuildPokemonMapFromASCII("tiny", []string{"."}, 1)
	require.NoError(t, err)

	assert.Equal(t, TilePos{X: 0, Y: 0}, m.PlayerSpawn)
	assert.True(t, m.Grid.IsWalkable(m.PlayerSpawn))
}

// Purpose: Pin current behavior when no explicit spawn exists and no walkable tile can be found nearby.
func TestBuildPokemonMapFromASCII_NoSpawnNoWalkableKeepsFallback(t *testing.T) {
	t.Parallel()

	m, err := BuildPokemonMapFromASCII("all_blocked", []string{
		"##",
		"##",
	}, 1)
	require.NoError(t, err)

	assert.Equal(t, TilePos{X: 1, Y: 1}, m.PlayerSpawn)
	assert.False(t, m.Grid.IsWalkable(m.PlayerSpawn))
}

// Purpose: Ensure builder validation catches malformed ASCII definitions and invalid tile sizes.
func TestBuildPokemonMapFromASCII_ValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		rows  []string
		tileSize float64
	}{
		{name: "empty", rows: nil, tileSize: 1},
		{name: "inconsistent width", rows: []string{"..", "..."}, tileSize: 1},
		{name: "unsupported char", rows: []string{".X"}, tileSize: 1},
		{name: "invalid tile size", rows: []string{".."}, tileSize: 0},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := BuildPokemonMapFromASCII("bad", tc.rows, tc.tileSize)
			require.Error(t, err)
		})
	}
}

// Purpose: Verify the example Route 1 map builds expected dimensions, spawn, and grass encounter configuration.
func TestNewRoute1_BuildsExpectedMapAndEncounters(t *testing.T) {
	t.Parallel()

	m, err := NewRoute1(32)
	require.NoError(t, err)

	assert.Equal(t, "route_1", m.Name)
	require.NotNil(t, m.Grid)
	assert.Equal(t, 32, m.Grid.W)
	assert.Equal(t, 16, m.Grid.H)
	require.Len(t, m.Tiles, m.Grid.W*m.Grid.H)
	require.NotNil(t, m.Encounters)

	// Spawn should be on a walkable path tile in the route.
	assert.True(t, m.Grid.InBounds(m.PlayerSpawn))
	assert.True(t, m.Grid.IsWalkable(m.PlayerSpawn))
	spawnKind, ok := m.TileAt(m.PlayerSpawn)
	require.True(t, ok)
	assert.Equal(t, TilePath, spawnKind)

	grassTable, ok := m.Encounters[TileGrass]
	require.True(t, ok)
	assert.InDelta(t, 0.15, grassTable.ChancePerStep, 1e-12)
	require.Len(t, grassTable.Slots, 3)

	totalWeight := 0
	species := map[string]bool{}
	for _, slot := range grassTable.Slots {
		assert.NotEmpty(t, slot.Species)
		assert.Greater(t, slot.MinLevel, 0)
		assert.GreaterOrEqual(t, slot.MaxLevel, slot.MinLevel)
		assert.Greater(t, slot.Weight, 0)
		totalWeight += slot.Weight
		species[slot.Species] = true
	}
	assert.Equal(t, 100, totalWeight)
	assert.True(t, species["Pidgey"])
	assert.True(t, species["Rattata"])
	assert.True(t, species["Caterpie"])

	// Spot-check a few representative terrain types exist and have expected movement properties.
	grassKind, ok := m.TileAt(TilePos{X: 16, Y: 1}) // within "GGGGGG" strip
	require.True(t, ok)
	assert.Equal(t, TileGrass, grassKind)
	assert.True(t, m.Grid.IsWalkable(TilePos{X: 16, Y: 1}))

	waterKind, ok := m.TileAt(TilePos{X: 25, Y: 2}) // within "~~~~" strip
	require.True(t, ok)
	assert.Equal(t, TileWater, waterKind)
	assert.False(t, m.Grid.IsWalkable(TilePos{X: 25, Y: 2}))

	houseKind, ok := m.TileAt(TilePos{X: 22, Y: 7}) // within house area
	require.True(t, ok)
	assert.Equal(t, TileHouseFloor, houseKind)
	assert.True(t, m.Grid.IsWalkable(TilePos{X: 22, Y: 7}))
}
