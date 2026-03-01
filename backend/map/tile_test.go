package gamemap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeStationaryMapFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stationary_map.txt")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

// Purpose: Ensure StationaryMap can be initialized directly from the ASCII map file format.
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

	k, ok := m.TileAt(TilePos{X: 0, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TilePath, k)
	assert.True(t, m.IsWalkable(TilePos{X: 0, Y: 0}))

	k, ok = m.TileAt(TilePos{X: 2, Y: 0})
	require.True(t, ok)
	assert.Equal(t, TileWater, k)
	assert.False(t, m.IsWalkable(TilePos{X: 2, Y: 0}))
}

// Purpose: Verify TileAt returns correct tile kinds for in-bounds coordinates and rejects out-of-bounds lookups.
func TestStationaryMap_TileAt_InBoundsAndOutOfBounds(t *testing.T) {
	t.Parallel()

	m, err := BuildStationaryMapFromASCII("tile_at", []string{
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
func TestBuildStationaryMapFromASCII_ParsesKindsAndWalkability(t *testing.T) {
	t.Parallel()

	m, err := BuildStationaryMapFromASCII("example", []string{
		"S.G",
		"#~H",
		"..D",
	}, 32)
	require.NoError(t, err)

	assert.Equal(t, "example", m.Name)
	assert.Equal(t, 3, m.W)
	assert.Equal(t, 3, m.H)
	require.Len(t, m.Tiles, 3)
	for y := range m.Tiles {
		require.Len(t, m.Tiles[y], 3)
	}

	type expect struct {
		pos      TilePos
		kind     TileKind
		walkable bool
	}
	cases := []expect{
		{TilePos{X: 0, Y: 0}, TilePath, true},       // S
		{TilePos{X: 1, Y: 0}, TilePath, true},       // .
		{TilePos{X: 2, Y: 0}, TileGrass, true},      // G
		{TilePos{X: 0, Y: 1}, TileWall, false},      // #
		{TilePos{X: 1, Y: 1}, TileWater, false},     // ~
		{TilePos{X: 2, Y: 1}, TileHouseFloor, true}, // H
		{TilePos{X: 2, Y: 2}, TileDoor, true},       // D
	}

	for _, tc := range cases {
		kind, ok := m.TileAt(tc.pos)
		require.True(t, ok, "TileAt(%v) should be in bounds", tc.pos)
		assert.Equal(t, tc.kind, kind, "unexpected tile kind at %v", tc.pos)
		assert.Equal(t, tc.walkable, m.IsWalkable(tc.pos), "unexpected walkability at %v", tc.pos)
	}
}

// Purpose: Ensure legacy spawn markers are parsed as normal walkable path tiles.
func TestBuildStationaryMapFromASCII_SpawnMarkerActsAsPathTile(t *testing.T) {
	t.Parallel()

	m, err := BuildStationaryMapFromASCII("spawn_marker", []string{
		"###",
		"#S#",
		"###",
	}, 1)
	require.NoError(t, err)

	kind, ok := m.TileAt(TilePos{X: 1, Y: 1})
	require.True(t, ok)
	assert.Equal(t, TilePath, kind)
	assert.True(t, m.IsWalkable(TilePos{X: 1, Y: 1}))
}

// Purpose: Ensure builder validation catches malformed ASCII definitions and invalid tile sizes.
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

// Purpose: Verify a representative map builds expected dimensions and terrain properties.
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
	m, err := BuildStationaryMapFromASCII("route_like", rows, 32)
	require.NoError(t, err)

	assert.Equal(t, "route_like", m.Name)
	assert.Equal(t, 32, m.W)
	assert.Equal(t, 16, m.H)
	require.Len(t, m.Tiles, m.H)
	for y := range m.Tiles {
		require.Len(t, m.Tiles[y], m.W)
	}

	// Spot-check a few representative terrain types exist and have expected movement properties.
	grassKind, ok := m.TileAt(TilePos{X: 16, Y: 1}) // within "GGGGGG" strip
	require.True(t, ok)
	assert.Equal(t, TileGrass, grassKind)
	assert.True(t, m.IsWalkable(TilePos{X: 16, Y: 1}))

	waterKind, ok := m.TileAt(TilePos{X: 25, Y: 2}) // within "~~~~" strip
	require.True(t, ok)
	assert.Equal(t, TileWater, waterKind)
	assert.False(t, m.IsWalkable(TilePos{X: 25, Y: 2}))

	houseKind, ok := m.TileAt(TilePos{X: 22, Y: 7}) // within house area
	require.True(t, ok)
	assert.Equal(t, TileHouseFloor, houseKind)
	assert.True(t, m.IsWalkable(TilePos{X: 22, Y: 7}))
}
