package gamemap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test organization for TAs:
// 1. ASCII file parsing and builder validation.
// 2. StationaryMap query and mutation behavior.
// 3. Direct tile movement semantics.

func writeStationaryMapFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stationary_map.txt")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func mustBuildStationaryMap(t *testing.T, name string, rows []string, tileSize float64) *StationaryMap {
	t.Helper()
	m, err := BuildStationaryMapFromASCII(name, rows, tileSize)
	require.NoError(t, err)
	return m
}

func requireWalkableTiles(t *testing.T, m *StationaryMap, want []TilePos) {
	t.Helper()
	require.Equal(t, want, m.WalkableTiles())
}

// Purpose: Verify the production map.txt parsing flow that world-server uses when loading a map file.
// Setup: Create a temporary ASCII map file with metadata header and two terrain rows.
// Inputs: "3\n2\n1\nS#~\nGHD\n".
// Oracle: The parsed map keeps the requested size, decodes tile kinds correctly, and preserves walkability.
func TestNewStationaryMap_FromASCIIFile(t *testing.T) {
	t.Parallel()

	path := writeStationaryMapFile(t, "3\n2\n1\nS#~\nGHD\n")
	m, err := NewStationaryMap("from_file", path)
	require.NoError(t, err)

	assert.Equal(t, "from_file", m.Name)
	assert.Equal(t, 3, m.W)
	assert.Equal(t, 2, m.H)
	require.Len(t, m.Tiles, 2)
	require.Len(t, m.Tiles[0], 3)
	require.Len(t, m.Tiles[1], 3)

	kind, ok := m.TileAt(TilePos{X: 0, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TilePath, kind)
	assert.True(t, m.IsWalkable(TilePos{X: 0, Y: 0}))

	kind, ok = m.TileAt(TilePos{X: 1, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TileWall, kind)
	assert.False(t, m.IsWalkable(TilePos{X: 1, Y: 0}))

	kind, ok = m.TileAt(TilePos{X: 2, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TileWater, kind)
	assert.True(t, m.IsWalkable(TilePos{X: 2, Y: 0}))

	kind, ok = m.TileAt(TilePos{X: 2, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TileDoor, kind)
	assert.True(t, m.IsWalkable(TilePos{X: 2, Y: 1}))
}

// Purpose: Validate file-format error handling for malformed map files.
// Setup: Table-driven temporary files plus one empty-path case.
// Inputs: Empty path, invalid width, missing rows, and unexpected extra content.
// Oracle: Every malformed file is rejected with an error so bad maps fail fast at startup.
func TestNewStationaryMap_FileValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		path    string
	}{
		{name: "empty path", path: ""},
		{name: "invalid width", content: "x\n2\n1\n..\n..\n"},
		{name: "missing rows", content: "2\n2\n1\n..\n"},
		{name: "extra content", content: "2\n1\n1\n..\nextra\n"},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := tc.path
			if tc.content != "" {
				path = writeStationaryMapFile(t, tc.content)
			}

			_, err := NewStationaryMap("bad", path)
			require.Error(t, err)
		})
	}
}

// Purpose: Verify the in-memory ASCII builder used by tests and tooling.
// Setup: Build a small 3x3 ASCII map containing each supported terrain marker.
// Inputs: Rows "S.G", "#~H", "..D".
// Oracle: Every representative tile decodes to the correct TileKind and walkability.
func TestBuildStationaryMapFromASCII_ParsesKindsAndWalkability(t *testing.T) {
	t.Parallel()

	m := mustBuildStationaryMap(t, "example", []string{
		"S.G",
		"#~H",
		"..D",
	}, 32)

	assert.Equal(t, "example", m.Name)
	assert.Equal(t, 3, m.W)
	assert.Equal(t, 3, m.H)
	require.Len(t, m.Tiles, 3)
	for y := range m.Tiles {
		require.Len(t, m.Tiles[y], 3)
	}

	type wantCase struct {
		pos      TilePos
		kind     TileKind
		walkable bool
	}

	for _, tc := range []wantCase{
		{TilePos{X: 0, Y: 0}, TilePath, true},
		{TilePos{X: 1, Y: 0}, TilePath, true},
		{TilePos{X: 2, Y: 0}, TileGrass, true},
		{TilePos{X: 0, Y: 1}, TileWall, false},
		{TilePos{X: 1, Y: 1}, TileWater, true},
		{TilePos{X: 2, Y: 1}, TileHouseFloor, true},
		{TilePos{X: 2, Y: 2}, TileDoor, true},
	} {
		kind, ok := m.TileAt(tc.pos)
		require.True(t, ok, "TileAt(%v) should be in bounds", tc.pos)
		assert.Equal(t, tc.kind, kind, "unexpected tile kind at %v", tc.pos)
		assert.Equal(t, tc.walkable, m.IsWalkable(tc.pos), "unexpected walkability at %v", tc.pos)
	}
}

// Purpose: Verify compatibility with map files that use 'S' as an ASCII marker for a path tile.
// Setup: Build a 3x3 map with a centered 'S'.
// Inputs: Query the center tile after parsing.
// Oracle: The parser decodes 'S' exactly like '.', as a normal walkable TilePath.
func TestBuildStationaryMapFromASCII_SMarkerParsesAsPathTile(t *testing.T) {
	t.Parallel()

	m := mustBuildStationaryMap(t, "spawn_marker", []string{
		"###",
		"#S#",
		"###",
	}, 1)

	kind, ok := m.TileAt(TilePos{X: 1, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TilePath, kind)
	assert.True(t, m.IsWalkable(TilePos{X: 1, Y: 1}))
}

// Purpose: Make builder validation boundaries explicit for the TA review.
// Setup: Table-driven malformed ASCII definitions.
// Inputs: Empty rows, inconsistent widths, unsupported symbols, and invalid tile size.
// Oracle: Every malformed input returns an error instead of creating a partial map.
func TestBuildStationaryMapFromASCII_ValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		rows     []string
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
			_, err := BuildStationaryMapFromASCII("bad", tc.rows, tc.tileSize)
			require.Error(t, err)
		})
	}
}

// Purpose: Verify TileAt and InBounds behavior for both valid and invalid coordinates.
// Setup: Build a 2x2 map with distinct terrain on each tile.
// Inputs: Query in-bounds and out-of-bounds TilePos values.
// Oracle: In-bounds lookups return the right TileKind; out-of-bounds lookups return ok=false.
func TestStationaryMap_TileAt_InBoundsAndOutOfBounds(t *testing.T) {
	t.Parallel()

	m := mustBuildStationaryMap(t, "tile_at", []string{
		"S#",
		"G~",
	}, 1)

	kind, ok := m.TileAt(TilePos{X: 0, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TilePath, kind)

	kind, ok = m.TileAt(TilePos{X: 1, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TileWall, kind)

	kind, ok = m.TileAt(TilePos{X: 0, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TileGrass, kind)

	kind, ok = m.TileAt(TilePos{X: 1, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TileWater, kind)

	assert.True(t, m.InBounds(TilePos{X: 1, Y: 1}))
	assert.False(t, m.InBounds(TilePos{X: -1, Y: 0}))
	assert.False(t, m.InBounds(TilePos{X: 2, Y: 1}))

	_, ok = m.TileAt(TilePos{X: -1, Y: 0})
	assert.False(t, ok)
	_, ok = m.TileAt(TilePos{X: 2, Y: 1})
	assert.False(t, ok)
}

// Purpose: Verify dimension-based construction for both blocked and walkable default fills.
// Setup: Build one map with defaultWalkable=true and one with defaultWalkable=false.
// Inputs: 2x2 dimensions.
// Oracle: The initial tile kinds and walkable tile cache reflect the requested default fill mode.
func TestNewStationaryMapFromDimensions_DefaultFillModes(t *testing.T) {
	t.Parallel()

	walkable, err := NewStationaryMapFromDimensions("walkable", 2, 2, 1, true)
	require.NoError(t, err)
	requireWalkableTiles(t, walkable, []TilePos{
		{X: 0, Y: 0},
		{X: 1, Y: 0},
		{X: 0, Y: 1},
		{X: 1, Y: 1},
	})
	kind, ok := walkable.TileAt(TilePos{X: 0, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TilePath, kind)

	blocked, err := NewStationaryMapFromDimensions("blocked", 2, 2, 1, false)
	require.NoError(t, err)
	require.Empty(t, blocked.WalkableTiles())
	kind, ok = blocked.TileAt(TilePos{X: 1, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TileWall, kind)
}

// Purpose: Ensure Clone provides a deep copy instead of aliasing internal slices.
// Setup: Build a map, clone it, then mutate the clone.
// Inputs: Toggle one tile in the clone from blocked to walkable.
// Oracle: The original map remains unchanged while the clone reflects the mutation.
func TestStationaryMap_Clone_IsDeepCopy(t *testing.T) {
	t.Parallel()

	original := mustBuildStationaryMap(t, "clone_src", []string{
		"#.",
		"..",
	}, 1)
	clone := original.Clone()
	require.NotNil(t, clone)

	clone.SetWalkable(TilePos{X: 0, Y: 0}, true)

	assert.False(t, original.IsWalkable(TilePos{X: 0, Y: 0}))
	assert.True(t, clone.IsWalkable(TilePos{X: 0, Y: 0}))
	requireWalkableTiles(t, original, []TilePos{
		{X: 1, Y: 0},
		{X: 0, Y: 1},
		{X: 1, Y: 1},
	})
	requireWalkableTiles(t, clone, []TilePos{
		{X: 0, Y: 0},
		{X: 1, Y: 0},
		{X: 0, Y: 1},
		{X: 1, Y: 1},
	})
}

// Purpose: Verify that SetWalkable updates both tile kind metadata and the cached walkable tile list.
// Setup: Start from a 2x2 map with one blocked tile.
// Inputs: Turn the blocked tile on, then turn a path tile off, then attempt an out-of-bounds toggle.
// Oracle: Tile kinds and WalkableTiles stay consistent with the latest legal mutation.
func TestStationaryMap_SetWalkable_UpdatesKindAndCache(t *testing.T) {
	t.Parallel()

	m := mustBuildStationaryMap(t, "toggle", []string{
		"#.",
		"..",
	}, 1)

	m.SetWalkable(TilePos{X: 0, Y: 0}, true)
	assert.True(t, m.IsWalkable(TilePos{X: 0, Y: 0}))
	kind, ok := m.TileAt(TilePos{X: 0, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TilePath, kind)
	requireWalkableTiles(t, m, []TilePos{
		{X: 0, Y: 0},
		{X: 1, Y: 0},
		{X: 0, Y: 1},
		{X: 1, Y: 1},
	})

	m.SetWalkable(TilePos{X: 1, Y: 0}, false)
	assert.False(t, m.IsWalkable(TilePos{X: 1, Y: 0}))
	kind, ok = m.TileAt(TilePos{X: 1, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TileWall, kind)
	requireWalkableTiles(t, m, []TilePos{
		{X: 0, Y: 0},
		{X: 0, Y: 1},
		{X: 1, Y: 1},
	})

	before := m.WalkableTiles()
	m.SetWalkable(TilePos{X: -1, Y: 0}, true)
	assert.Equal(t, before, m.WalkableTiles())
}

// Purpose: Verify Fill rebuilds a uniform map and refreshes the walkable tile cache.
// Setup: Create a 2x2 blocked map from dimensions.
// Inputs: Call Fill(true) and then Fill(false).
// Oracle: All tiles become walkable paths after Fill(true) and all become blocked walls after Fill(false).
func TestStationaryMap_Fill_RebuildsWalkableTiles(t *testing.T) {
	t.Parallel()

	m, err := NewStationaryMapFromDimensions("fill", 2, 2, 1, false)
	require.NoError(t, err)
	require.Empty(t, m.WalkableTiles())

	m.Fill(true)
	requireWalkableTiles(t, m, []TilePos{
		{X: 0, Y: 0},
		{X: 1, Y: 0},
		{X: 0, Y: 1},
		{X: 1, Y: 1},
	})
	kind, ok := m.TileAt(TilePos{X: 1, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TilePath, kind)

	m.Fill(false)
	require.Empty(t, m.WalkableTiles())
	kind, ok = m.TileAt(TilePos{X: 1, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TileWall, kind)
}

// Purpose: Ensure WalkableTiles returns a defensive copy instead of exposing internal state.
// Setup: Build a simple walkable map and capture the returned slice.
// Inputs: Mutate the returned slice in the test.
// Oracle: A second WalkableTiles call still returns the original row-major walkable tile order.
func TestStationaryMap_WalkableTiles_ReturnsCopy(t *testing.T) {
	t.Parallel()

	m := mustBuildStationaryMap(t, "walkable_copy", []string{
		"..",
	}, 1)

	got := m.WalkableTiles()
	require.Len(t, got, 2)
	got[0] = TilePos{X: 99, Y: 99}

	requireWalkableTiles(t, m, []TilePos{
		{X: 0, Y: 0},
		{X: 1, Y: 0},
	})
}

// Purpose: Directly test StationaryMap.MoveTile independent of AuthoritativeWorld.
// Setup: Small maps that isolate successful moves, terrain hits, out-of-bounds hits, and ignored inputs.
// Inputs: Valid movement, blocked movement, zero input, and contradictory input masks.
// Oracle: MoveTile returns the correct destination plus accurate moved/hit flags in each case.
func TestStationaryMap_MoveTile_MovementAndBlocking(t *testing.T) {
	t.Parallel()

	open := mustBuildStationaryMap(t, "open", []string{
		"...",
		"...",
	}, 1)
	walled := mustBuildStationaryMap(t, "walled", []string{
		".#",
		"..",
	}, 1)

	t.Run("move right into walkable tile", func(t *testing.T) {
		to, moved, hit := open.MoveTile(TilePos{X: 0, Y: 0}, InRight)
		assert.Equal(t, TilePos{X: 1, Y: 0}, to)
		assert.True(t, moved)
		assert.False(t, hit)
	})

	t.Run("move down into walkable tile", func(t *testing.T) {
		to, moved, hit := open.MoveTile(TilePos{X: 0, Y: 0}, InDown)
		assert.Equal(t, TilePos{X: 0, Y: 1}, to)
		assert.True(t, moved)
		assert.False(t, hit)
	})

	t.Run("blocked by wall", func(t *testing.T) {
		to, moved, hit := walled.MoveTile(TilePos{X: 0, Y: 0}, InRight)
		assert.Equal(t, TilePos{X: 0, Y: 0}, to)
		assert.False(t, moved)
		assert.True(t, hit)
	})

	t.Run("blocked by out of bounds", func(t *testing.T) {
		to, moved, hit := open.MoveTile(TilePos{X: 0, Y: 0}, InLeft)
		assert.Equal(t, TilePos{X: 0, Y: 0}, to)
		assert.False(t, moved)
		assert.True(t, hit)
	})

	t.Run("zero input ignored", func(t *testing.T) {
		to, moved, hit := open.MoveTile(TilePos{X: 1, Y: 0}, 0)
		assert.Equal(t, TilePos{X: 1, Y: 0}, to)
		assert.False(t, moved)
		assert.False(t, hit)
	})

	t.Run("contradictory horizontal input ignored", func(t *testing.T) {
		to, moved, hit := open.MoveTile(TilePos{X: 1, Y: 0}, InLeft|InRight)
		assert.Equal(t, TilePos{X: 1, Y: 0}, to)
		assert.False(t, moved)
		assert.False(t, hit)
	})
}

// Purpose: Keep one larger spot-check that resembles the production map more than a toy example.
// Setup: Parse a representative route-like ASCII layout with walls, grass, water, and house floors.
// Inputs: A 32x16 ASCII map.
// Oracle: Dimensions match, and representative terrain tiles retain their intended kind and walkability.
func TestBuildStationaryMapFromASCII_BuildsExpectedMap(t *testing.T) {
	t.Parallel()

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
	m := mustBuildStationaryMap(t, "route_like", rows, 32)

	assert.Equal(t, "route_like", m.Name)
	assert.Equal(t, 32, m.W)
	assert.Equal(t, 16, m.H)
	require.Len(t, m.Tiles, m.H)
	for y := range m.Tiles {
		require.Len(t, m.Tiles[y], m.W)
	}

	grassKind, ok := m.TileAt(TilePos{X: 16, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TileGrass, grassKind)
	assert.True(t, m.IsWalkable(TilePos{X: 16, Y: 1}))

	waterKind, ok := m.TileAt(TilePos{X: 25, Y: 2})
	require.True(t, ok)
	assert.Equal(t, TileWater, waterKind)
	assert.True(t, m.IsWalkable(TilePos{X: 25, Y: 2}))

	houseKind, ok := m.TileAt(TilePos{X: 22, Y: 7})
	require.True(t, ok)
	assert.Equal(t, TileHouseFloor, houseKind)
	assert.True(t, m.IsWalkable(TilePos{X: 22, Y: 7}))
}
