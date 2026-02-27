package battle

import "testing"

func TestCalculateDamageMinimumOne(t *testing.T) {
	attacker := &BattleTermState{Power: 1}
	defender := &BattleTermState{Power: 999}
	move := BattleMove{Power: 1}
	if got := CalculateDamage(attacker, defender, move); got != 1 {
		t.Fatalf("expected min damage of 1, got %d", got)
	}
}

func TestMoveHitsDeterministic(t *testing.T) {
	a := MoveHits("battle-x", 3, "p1", "move-1", 65)
	b := MoveHits("battle-x", 3, "p1", "move-1", 65)
	if a != b {
		t.Fatal("expected deterministic hit result")
	}
}

func TestDecodeMovesFallback(t *testing.T) {
	moves := DecodeMoves([]byte(`{"bad":"shape"}`))
	if len(moves) == 0 {
		t.Fatal("expected fallback move")
	}
	if moves[0].MoveID == "" {
		t.Fatal("expected fallback move ID")
	}
}
