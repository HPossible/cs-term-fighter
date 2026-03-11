package battle

import "testing"

func TestLevelFromXPThresholds(t *testing.T) {
	cases := []struct {
		xp   int
		want int
	}{
		{xp: -10, want: 1},
		{xp: 0, want: 1},
		{xp: 9, want: 1},
		{xp: 10, want: 2},
		{xp: 49, want: 2},
		{xp: 50, want: 3},
		{xp: 139, want: 3},
		{xp: 140, want: 4},
		{xp: 299, want: 4},
		{xp: 300, want: 5},
		{xp: 9999, want: 5},
	}
	for _, tc := range cases {
		if got := LevelFromXP(tc.xp); got != tc.want {
			t.Fatalf("LevelFromXP(%d) = %d, want %d", tc.xp, got, tc.want)
		}
	}
}

func TestGenerateTermStatsDeterministicAndBounded(t *testing.T) {
	for level := MinTermLevel; level <= MaxTermLevel; level++ {
		a := GenerateTermStats("owned-term-1", level)
		b := GenerateTermStats("owned-term-1", level)
		if a != b {
			t.Fatalf("stats should be deterministic at level %d", level)
		}

		hpMin, hpMax := 40*level, 50*level
		if a.MaxHP < hpMin || a.MaxHP > hpMax {
			t.Fatalf("hp out of bounds at level %d: got %d want [%d,%d]", level, a.MaxHP, hpMin, hpMax)
		}
		powerMin, powerMax := 5+10*level, 15+15*level
		if a.Power < powerMin || a.Power > powerMax {
			t.Fatalf("power out of bounds at level %d: got %d want [%d,%d]", level, a.Power, powerMin, powerMax)
		}
	}
}

func TestScaleMovesForLevelBounds(t *testing.T) {
	base := []BattleMove{
		{MoveID: "m1", Name: "Move 1"},
		{MoveID: "m2", Name: "Move 2"},
	}
	for level := MinTermLevel; level <= MaxTermLevel; level++ {
		moves := ScaleMovesForLevel("owned-term-1", level, base)
		if len(moves) != len(base) {
			t.Fatalf("expected %d moves, got %d", len(base), len(moves))
		}
		for _, move := range moves {
			if move.Remaining != level+1 {
				t.Fatalf("move remaining should equal level+1: got %d want %d", move.Remaining, level+1)
			}
			minPower, maxPower := 5+10*level, 15+15*level
			if move.Power < minPower || move.Power > maxPower {
				t.Fatalf("move power out of bounds at level %d: %d", level, move.Power)
			}
			minAcc, maxAcc := 50+3*level, 60+8*level
			if maxAcc > 100 {
				maxAcc = 100
			}
			if move.Accuracy < minAcc || move.Accuracy > maxAcc {
				t.Fatalf("move accuracy out of bounds at level %d: %d", level, move.Accuracy)
			}
		}
	}
}
