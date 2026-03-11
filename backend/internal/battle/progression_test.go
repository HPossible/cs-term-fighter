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

func TestScaleProgressionValue(t *testing.T) {
	if got := ScaleProgressionValue(100, 1); got != 100 {
		t.Fatalf("level 1 scaling mismatch: %d", got)
	}
	if got := ScaleProgressionValue(100, 2); got != 120 {
		t.Fatalf("level 2 scaling mismatch: %d", got)
	}
	if got := ScaleProgressionValue(100, 3); got != 144 {
		t.Fatalf("level 3 scaling mismatch: %d", got)
	}
	if got := ScaleProgressionValue(100, 4); got != 172 {
		t.Fatalf("level 4 scaling mismatch: %d", got)
	}
	if got := ScaleProgressionValue(100, 5); got != 207 {
		t.Fatalf("level 5 scaling mismatch: %d", got)
	}
}

func TestGenerateTermStatsFromCatalog(t *testing.T) {
	statsL1 := GenerateTermStatsForTerm("recursion", 1)
	if statsL1.MaxHP != 108 {
		t.Fatalf("expected recursion L1 hp 108, got %d", statsL1.MaxHP)
	}
	statsL2 := GenerateTermStatsForTerm("recursion", 2)
	if statsL2.MaxHP != 129 {
		t.Fatalf("expected recursion L2 hp 129, got %d", statsL2.MaxHP)
	}
	geminiL1 := GenerateTermStatsForTerm("gemini", 1)
	if geminiL1.MaxHP != 148 {
		t.Fatalf("expected gemini L1 hp 148, got %d", geminiL1.MaxHP)
	}
	geminiL2 := GenerateTermStatsForTerm("gemini", 2)
	if geminiL2.MaxHP != 177 {
		t.Fatalf("expected gemini L2 hp 177, got %d", geminiL2.MaxHP)
	}
}

func TestScaleMovesForLevel_CatalogPPAndAccStable(t *testing.T) {
	movesL1 := ScaleMovesForLevel("react", 1, nil)
	movesL3 := ScaleMovesForLevel("react", 3, nil)
	if len(movesL1) != 4 || len(movesL3) != 4 {
		t.Fatalf("expected 4 catalog moves, got %d and %d", len(movesL1), len(movesL3))
	}
	if movesL1[1].Power != 30 {
		t.Fatalf("expected react util2 L1 damage 30, got %d", movesL1[1].Power)
	}
	if movesL3[1].Power != 43 {
		t.Fatalf("expected react util2 L3 damage 43, got %d", movesL3[1].Power)
	}
	if movesL1[0].Remaining != movesL3[0].Remaining {
		t.Fatalf("expected PP unchanged across levels")
	}
	if movesL1[0].Accuracy != movesL3[0].Accuracy {
		t.Fatalf("expected accuracy unchanged across levels")
	}
}
