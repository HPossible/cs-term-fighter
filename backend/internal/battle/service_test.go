package battle

import (
	"context"
	"net/http"
	"testing"
)

type fakeBattleStore struct {
	states map[string]*BattleState
}

func (f *fakeBattleStore) SaveState(_ context.Context, state *BattleState) error {
	if f.states == nil {
		f.states = map[string]*BattleState{}
	}
	clone := *state
	f.states[state.BattleID] = &clone
	return nil
}

func (f *fakeBattleStore) LoadState(_ context.Context, battleID string) (*BattleState, error) {
	if s, ok := f.states[battleID]; ok {
		clone := *s
		return &clone, nil
	}
	return nil, NewError(http.StatusNotFound, "battle not found")
}

type fakePresenceStore struct {
	status map[string]string
}

func (f *fakePresenceStore) EnsureNotInBattle(_ context.Context, userID string) error {
	if f.status[userID] == "IN_BATTLE" {
		return NewError(http.StatusConflict, "already in battle")
	}
	return nil
}

func (f *fakePresenceStore) SetStatus(_ context.Context, userID string, status string) error {
	if f.status == nil {
		f.status = map[string]string{}
	}
	f.status[userID] = status
	return nil
}

type fakeRosterStore struct {
	sides map[string]BattleSideState
}

func (f *fakeRosterStore) LoadBattleSide(_ context.Context, userID string, _ int) (BattleSideState, error) {
	s, ok := f.sides[userID]
	if !ok {
		return BattleSideState{}, NewError(http.StatusNotFound, "missing user")
	}
	return s, nil
}

type fakeCompletionStore struct {
	calls int
}

func (f *fakeCompletionStore) PersistCompletion(_ context.Context, _ *BattleState, _ string) error {
	f.calls++
	return nil
}

func testSide(playerID string, username string) BattleSideState {
	return BattleSideState{
		PlayerID:        playerID,
		Username:        username,
		StartingElo:     1200,
		CurrentElo:      1200,
		ActiveTermIndex: 0,
		Terms: []BattleTermState{
			{
				OwnedTermID: "term-" + playerID,
				Name:        "Term-" + playerID,
				HP:          100,
				MaxHP:       100,
				Power:       50,
				Moves:       []BattleMove{{MoveID: "hit", Name: "Hit", Power: 30, Accuracy: 100, Remaining: 10}},
			},
		},
	}
}

func TestServiceCreateBattleAndTurnSwitch(t *testing.T) {
	battleStore := &fakeBattleStore{}
	presenceStore := &fakePresenceStore{status: map[string]string{}}
	completionStore := &fakeCompletionStore{}
	service := NewService(ServiceConfig{
		BattleStore:   battleStore,
		PresenceStore: presenceStore,
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSide("p1", "A"),
			"p2": testSide("p2", "B"),
		}},
		CompleteStore: completionStore,
		RosterSize:    1,
		EloKFactor:    32,
	})

	created, err := service.CreateBattle(context.Background(), "p1", "p2")
	if err != nil {
		t.Fatalf("create battle failed: %v", err)
	}

	updated, err := service.SubmitMove(context.Background(), created.BattleID, "p1", "hit")
	if err != nil {
		t.Fatalf("submit move failed: %v", err)
	}

	if updated.TurnPlayerID != "p2" {
		t.Fatalf("expected turn to switch to p2, got %s", updated.TurnPlayerID)
	}
	if completionStore.calls != 0 {
		t.Fatalf("battle should not be completed yet")
	}
}

func TestServiceForfeitCompletesBattle(t *testing.T) {
	battleStore := &fakeBattleStore{}
	presenceStore := &fakePresenceStore{status: map[string]string{}}
	completionStore := &fakeCompletionStore{}
	service := NewService(ServiceConfig{
		BattleStore:   battleStore,
		PresenceStore: presenceStore,
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSide("p1", "A"),
			"p2": testSide("p2", "B"),
		}},
		CompleteStore: completionStore,
		RosterSize:    1,
		EloKFactor:    32,
	})

	created, err := service.CreateBattle(context.Background(), "p1", "p2")
	if err != nil {
		t.Fatalf("create battle failed: %v", err)
	}

	finished, err := service.Forfeit(context.Background(), created.BattleID, "p1")
	if err != nil {
		t.Fatalf("forfeit failed: %v", err)
	}

	if finished.Status != BattleStatusCompleted {
		t.Fatalf("expected completed battle status, got %s", finished.Status)
	}
	if finished.WinnerPlayerID == nil || *finished.WinnerPlayerID != "p2" {
		t.Fatalf("expected winner p2")
	}
	if completionStore.calls != 1 {
		t.Fatalf("expected completion to persist once, got %d", completionStore.calls)
	}
}
