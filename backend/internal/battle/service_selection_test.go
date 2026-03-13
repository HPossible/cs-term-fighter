package battle

import (
	"context"
	"net/http"
	"testing"
)

func TestNormalizeSelectedTermIDs(t *testing.T) {
	t.Run("returns nil for empty input", func(t *testing.T) {
		got, err := normalizeSelectedTermIDs(nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Fatalf("expected nil result for empty input, got %#v", got)
		}
	})

	t.Run("trims and deduplicates values", func(t *testing.T) {
		got, err := normalizeSelectedTermIDs([]string{" term-a ", "term-b", "term-a", "term-c"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 3 {
			t.Fatalf("expected 3 unique ids, got %d (%#v)", len(got), got)
		}
		if got[0] != "term-a" || got[1] != "term-b" || got[2] != "term-c" {
			t.Fatalf("unexpected normalized order: %#v", got)
		}
	})

	t.Run("rejects blank-only input", func(t *testing.T) {
		_, err := normalizeSelectedTermIDs([]string{" ", "\t", "\n"})
		if err == nil {
			t.Fatal("expected blank-only input to fail")
		}
		de, ok := AsDomainError(err)
		if !ok || de.Code != http.StatusBadRequest {
			t.Fatalf("expected bad request domain error, got %v", err)
		}
	})

	t.Run("rejects more than 3 unique ids", func(t *testing.T) {
		_, err := normalizeSelectedTermIDs([]string{"a", "b", "c", "d"})
		if err == nil {
			t.Fatal("expected too many term ids to fail")
		}
		de, ok := AsDomainError(err)
		if !ok || de.Code != http.StatusBadRequest {
			t.Fatalf("expected bad request domain error, got %v", err)
		}
	})
}

func TestServiceCreateBattleRejectsBlankSelectedTermIDs(t *testing.T) {
	service := NewService(ServiceConfig{
		BattleStore:   &fakeBattleStore{},
		PresenceStore: &fakePresenceStore{status: map[string]string{}},
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSide("p1", "A"),
			"p2": testSide("p2", "B"),
		}},
		CompleteStore: &fakeCompletionStore{},
	})

	_, err := service.CreateBattle(context.Background(), "p1", "p2", []string{"", "   "}, nil)
	if err == nil {
		t.Fatal("expected create battle to reject blank selected term ids")
	}
	de, ok := AsDomainError(err)
	if !ok || de.Code != http.StatusBadRequest {
		t.Fatalf("expected bad request domain error, got %v", err)
	}
}

func TestServiceCreateWildBattleRejectsTooManySelectedTermIDs(t *testing.T) {
	service := NewService(ServiceConfig{
		BattleStore:   &fakeBattleStore{},
		PresenceStore: &fakePresenceStore{status: map[string]string{}},
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSide("p1", "A"),
		}},
		CompleteStore: &fakeCompletionStore{},
	})

	_, err := service.CreateWildBattle(context.Background(), "p1", WildEncounter{
		ID:      "enc-too-many",
		Species: "python",
		Level:   2,
	}, []string{"t1", "t2", "t3", "t4"})
	if err == nil {
		t.Fatal("expected create wild battle to reject more than 3 selected ids")
	}
	de, ok := AsDomainError(err)
	if !ok || de.Code != http.StatusBadRequest {
		t.Fatalf("expected bad request domain error, got %v", err)
	}
}
