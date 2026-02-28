package gamemap

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustGridFromASCII(t *testing.T, rows []string) *Grid {
	t.Helper()
	g, err := FromASCII(rows, 1)
	require.NoError(t, err)
	return g
}

// Purpose: Validate grid constructor input checks and default walkability initialization.
func TestNewGridValidationAndDefaults(t *testing.T) {
	t.Parallel()

	_, err := NewGrid(0, 2, 1, false)
	require.Error(t, err)

	_, err = NewGrid(2, 2, 0, false)
	require.Error(t, err)

	g, err := NewGrid(3, 2, 1, true)
	require.NoError(t, err)
	require.Len(t, g.Walkable, 6)
	for i := range g.Walkable {
		assert.True(t, g.Walkable[i])
	}
}

// Purpose: Cover walkability APIs plus world-to-tile conversion edge behavior.
func TestGridWalkabilityOpsAndWorldToTile(t *testing.T) {
	t.Parallel()

	g, err := NewGrid(2, 2, 32, false)
	require.NoError(t, err)

	assert.True(t, g.InBounds(TilePos{X: 1, Y: 1}))
	assert.False(t, g.InBounds(TilePos{X: 2, Y: 1}))
	assert.False(t, g.IsWalkable(TilePos{X: -1, Y: 0}))

	g.SetWalkable(TilePos{X: 1, Y: 0}, true)
	assert.True(t, g.IsWalkable(TilePos{X: 1, Y: 0}))

	// Out-of-bounds writes should be ignored.
	g.SetWalkable(TilePos{X: 10, Y: 10}, true)
	assert.False(t, g.IsWalkable(TilePos{X: 0, Y: 0}))

	g.Fill(true)
	for _, w := range g.Walkable {
		assert.True(t, w)
	}

	assert.Equal(t, TilePos{X: 1, Y: 0}, g.WorldToTile(Vec2{X: 63.9, Y: 0.1}))
	assert.Equal(t, TilePos{X: -1, Y: -1}, g.WorldToTile(Vec2{X: -0.01, Y: -0.01}))
}

// Purpose: Ensure TileCenter returns the center point of the tile in world coordinates.
func TestGridTileCenter(t *testing.T) {
	t.Parallel()

	g, err := NewGrid(3, 3, 32, true)
	require.NoError(t, err)

	center := g.TileCenter(TilePos{X: 2, Y: 1})
	assert.Equal(t, Vec2{X: 80, Y: 48}, center)
}

// Purpose: Verify one-tile movement succeeds on walkable tiles and reports blocked terrain.
func TestGridMoveTile(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		"...",
		".#.",
		"...",
	})

	to, moved, hit := g.MoveTile(TilePos{X: 0, Y: 1}, InRight)
	assert.Equal(t, TilePos{X: 0, Y: 1}, to)
	assert.False(t, moved)
	assert.True(t, hit)

	to, moved, hit = g.MoveTile(TilePos{X: 0, Y: 0}, InUp)
	assert.Equal(t, TilePos{X: 0, Y: 0}, to)
	assert.False(t, moved)
	assert.True(t, hit)

	to, moved, hit = g.MoveTile(TilePos{X: 0, Y: 0}, InRight)
	assert.Equal(t, TilePos{X: 1, Y: 0}, to)
	assert.True(t, moved)
	assert.False(t, hit)
}

// Purpose: Pin input-cancel and diagonal-step semantics for discrete movement.
func TestGridMoveTile_InputSemantics(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		"...",
		"...",
		"...",
	})

	to, moved, hit := g.MoveTile(TilePos{X: 1, Y: 1}, InLeft|InRight)
	assert.Equal(t, TilePos{X: 1, Y: 1}, to)
	assert.False(t, moved)
	assert.False(t, hit)

	to, moved, hit = g.MoveTile(TilePos{X: 1, Y: 1}, InUp|InRight)
	assert.Equal(t, TilePos{X: 2, Y: 0}, to)
	assert.True(t, moved)
	assert.False(t, hit)
}

// Purpose: Verify ASCII debug builder parses walkability and rejects malformed input.
func TestFromASCII_ParseAndValidation(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		".#.",
		"..#",
	})
	assert.True(t, g.IsWalkable(TilePos{X: 0, Y: 0}))
	assert.False(t, g.IsWalkable(TilePos{X: 1, Y: 0}))
	assert.False(t, g.IsWalkable(TilePos{X: 2, Y: 1}))

	_, err := FromASCII([]string{}, 1)
	require.Error(t, err)

	_, err = FromASCII([]string{"..", "..."}, 1)
	require.Error(t, err)

	_, err = FromASCII([]string{".X"}, 1)
	require.Error(t, err)
}
