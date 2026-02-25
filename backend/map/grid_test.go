package gamemap

import (
	"math"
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

// Purpose: Ensure movement intent normalization keeps diagonal speed constant and opposite inputs cancel out.
func TestInputMaskDirVec_NormalizesAndCancels(t *testing.T) {
	t.Parallel()

	diag := (InUp | InRight).DirVec()
	assert.InDelta(t, 1/math.Sqrt2, diag.X, 1e-9)
	assert.InDelta(t, -1/math.Sqrt2, diag.Y, 1e-9)
	assert.InDelta(t, 1.0, diag.Len(), 1e-9)

	cancel := (InLeft | InRight | InUp | InDown).DirVec()
	assert.Equal(t, Vec2{}, cancel)
}

// Purpose: Cover basic walkability APIs plus world-to-tile conversion edge behavior.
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

// Purpose: Verify nearest-walkable lookup returns the closest tile and respects search radius limits.
func TestNearestWalkable_FindsClosestAndRespectsRadius(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		"#####",
		"##.##",
		"#####",
	})

	start := TilePos{X: 1, Y: 1} // blocked
	_, ok := g.NearestWalkable(start, 0)
	assert.False(t, ok)

	tile, ok := g.NearestWalkable(start, 1)
	require.True(t, ok)
	assert.Equal(t, TilePos{X: 2, Y: 1}, tile)

	same, ok := g.NearestWalkable(TilePos{X: 2, Y: 1}, 0)
	require.True(t, ok)
	assert.Equal(t, TilePos{X: 2, Y: 1}, same)
}

// Purpose: Confirm circle collision detects blocked tiles and treats map edges as solid.
func TestCollidesCircle_BlockedTileAndOutOfBounds(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		".....",
		"..#..",
		".....",
	})

	assert.False(t, g.CollidesCircle(Vec2{X: 0.5, Y: 0.5}, 0.2))
	assert.True(t, g.CollidesCircle(Vec2{X: 2.5, Y: 1.5}, 0.2))
	assert.True(t, g.CollidesCircle(Vec2{X: 0.1, Y: 0.5}, 0.2)) // overlaps x < 0
}

// Purpose: Pin inclusive collision semantics when a circle exactly touches a blocked tile boundary.
func TestCollidesCircle_TangentContactCountsAsCollision(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		"..",
		".#",
		"..",
	})
	assert.True(t, g.CollidesCircle(Vec2{X: 0.5, Y: 1.5}, 0.5))
}

// Purpose: Verify X-then-Y resolution produces wall sliding instead of hard stopping on diagonals.
func TestMoveWithCollision_WallSlide(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		".....",
		".#...",
		".#...",
		".#...",
		".....",
	})

	start := Vec2{X: 0.79, Y: 1.5}
	newPos, hit := g.MoveWithCollision(start, Vec2{X: 0.5, Y: 0.5}, 0.2)

	assert.True(t, hit)
	assert.InDelta(t, start.X, newPos.X, 1e-9)
	assert.Greater(t, newPos.Y, start.Y)
}

// Purpose: Ensure movement substepping prevents tunneling through a blocked tile on large deltas.
func TestMoveWithCollision_SubstepsPreventTunneling(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		"..#..",
	})

	newPos, hit := g.MoveWithCollision(Vec2{X: 0.5, Y: 0.5}, Vec2{X: 3.0, Y: 0}, 0.2)

	assert.True(t, hit)
	assert.InDelta(t, 1.75, newPos.X, 1e-9)
	assert.InDelta(t, 0.5, newPos.Y, 1e-9)
}

// Purpose: Validate `Step` returns terrain-hit and tile-entry signals for both free and blocked movement.
func TestStep_ReportsTileEntryAndHits(t *testing.T) {
	t.Parallel()

	openGrid := mustGridFromASCII(t, []string{"...."})
	newPos, enteredNewTile, hit := openGrid.Step(
		Vec2{X: 0.5, Y: 0.5},
		InRight,
		1.0,
		0.7,
		0.1,
	)

	assert.False(t, hit)
	assert.True(t, enteredNewTile)
	assert.Greater(t, newPos.X, 1.0)

	wallGrid := mustGridFromASCII(t, []string{".#.."})
	newPos, enteredNewTile, hit = wallGrid.Step(
		Vec2{X: 0.5, Y: 0.5},
		InRight,
		1.0,
		1.0,
		0.2,
	)

	assert.True(t, hit)
	assert.False(t, enteredNewTile)
	assert.Less(t, newPos.X, 1.0)
}

// Purpose: Ensure no input produces a stable position with no collision or tile-crossing side effects.
func TestStep_NoInput_NoMovement(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{"...."})
	start := Vec2{X: 1.25, Y: 0.5}

	newPos, enteredNewTile, hit := g.Step(start, 0, 5.0, 1.0, 0.1)
	assert.Equal(t, start, newPos)
	assert.False(t, enteredNewTile)
	assert.False(t, hit)
}

// Purpose: Show multiple players can be simulated against the same static grid without mutating terrain data.
func TestStep_MultiplePlayersUseSharedGridIndependently(t *testing.T) {
	t.Parallel()

	g := mustGridFromASCII(t, []string{
		"......",
		".####.",
		"......",
	})

	aPos, aEntered, aHit := g.Step(Vec2{X: 0.5, Y: 0.5}, InRight, 1.0, 0.6, 0.1)
	bPos, bEntered, bHit := g.Step(Vec2{X: 5.5, Y: 2.5}, InLeft, 1.0, 0.6, 0.1)

	assert.False(t, aHit)
	assert.False(t, bHit)
	assert.True(t, aEntered)
	assert.True(t, bEntered)
	assert.Greater(t, aPos.X, 1.0)
	assert.Less(t, bPos.X, 5.0)

	// Shared terrain data should remain unchanged after independent player movement.
	assert.False(t, g.IsWalkable(TilePos{X: 1, Y: 1}))
	assert.False(t, g.IsWalkable(TilePos{X: 4, Y: 1}))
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
