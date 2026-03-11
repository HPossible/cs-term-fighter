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

func (f *fakeRosterStore) LoadBattleSide(_ context.Context, userID string, _ int, _ []string) (BattleSideState, error) {
	s, ok := f.sides[userID]
	if !ok {
		return BattleSideState{}, NewError(http.StatusNotFound, "missing user")
	}
	return s, nil
}

func (f *fakeRosterStore) ListBattleReadyUsers(_ context.Context, _ int, _ int) ([]BattleReadyUser, error) {
	return nil, nil
}

type fakeCompletionStore struct {
	calls int
}

func (f *fakeCompletionStore) PersistCompletion(_ context.Context, _ *BattleState, _ string) error {
	f.calls++
	return nil
}

type fakeBroadcaster struct {
	versions    []int64
	turnPlayers []string
}

func (f *fakeBroadcaster) BroadcastSnapshot(state *BattleState) {
	f.versions = append(f.versions, state.Version)
	f.turnPlayers = append(f.turnPlayers, state.TurnPlayerID)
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

func testSideWithTwoTerms(playerID string, username string) BattleSideState {
	return BattleSideState{
		PlayerID:        playerID,
		Username:        username,
		StartingElo:     1200,
		CurrentElo:      1200,
		ActiveTermIndex: 0,
		Terms: []BattleTermState{
			{
				OwnedTermID: "term-" + playerID + "-1",
				Name:        "Term-" + playerID + "-1",
				HP:          100,
				MaxHP:       100,
				Power:       50,
				Moves:       []BattleMove{{MoveID: "hit", Name: "Hit", Power: 30, Accuracy: 100, Remaining: 10}},
			},
			{
				OwnedTermID: "term-" + playerID + "-2",
				Name:        "Term-" + playerID + "-2",
				HP:          100,
				MaxHP:       100,
				Power:       45,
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

	created, err := service.CreateBattle(context.Background(), "p1", "p2", nil, nil)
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

	created, err := service.CreateBattle(context.Background(), "p1", "p2", nil, nil)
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
	if got := presenceStore.status["p1"]; got != "ONLINE" {
		t.Fatalf("expected forfeiting player p1 to return ONLINE, got %q", got)
	}
	if got := presenceStore.status["p2"]; got != "ONLINE" {
		t.Fatalf("expected opponent player p2 to return ONLINE, got %q", got)
	}
}

func TestServiceCreateWildBattleAndAutoTurn(t *testing.T) {
	battleStore := &fakeBattleStore{}
	presenceStore := &fakePresenceStore{status: map[string]string{}}
	completionStore := &fakeCompletionStore{}
	service := NewService(ServiceConfig{
		BattleStore:   battleStore,
		PresenceStore: presenceStore,
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSide("p1", "A"),
		}},
		CompleteStore: completionStore,
		RosterSize:    1,
		EloKFactor:    32,
	})

	created, err := service.CreateWildBattle(context.Background(), "p1", WildEncounter{
		ID:      "enc-1",
		Species: "python",
		Level:   2,
	}, nil)
	if err != nil {
		t.Fatalf("create wild battle failed: %v", err)
	}

	updated, err := service.SubmitMove(context.Background(), created.BattleID, "p1", "hit")
	if err != nil {
		t.Fatalf("submit move failed: %v", err)
	}
	if updated.Status != BattleStatusOngoing {
		t.Fatalf("expected battle to remain ongoing")
	}
	if updated.PendingSwitchFor != nil {
		t.Fatalf("did not expect switch requirement after first exchange")
	}
	if updated.TurnPlayerID != "wild:enc-1" {
		t.Fatalf("expected submit response to hand turn to wild side, got %s", updated.TurnPlayerID)
	}

	latest, err := service.GetBattle(context.Background(), created.BattleID)
	if err != nil {
		t.Fatalf("get battle failed: %v", err)
	}
	if latest.TurnPlayerID != "p1" {
		t.Fatalf("expected persisted state to resolve wild auto-turn back to p1, got %s", latest.TurnPlayerID)
	}
}

func TestServiceCreateWildBattleRejectsInvalidLevel(t *testing.T) {
	battleStore := &fakeBattleStore{}
	presenceStore := &fakePresenceStore{status: map[string]string{}}
	service := NewService(ServiceConfig{
		BattleStore:   battleStore,
		PresenceStore: presenceStore,
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSide("p1", "A"),
		}},
		CompleteStore: &fakeCompletionStore{},
		RosterSize:    1,
		EloKFactor:    32,
	})

	_, err := service.CreateWildBattle(context.Background(), "p1", WildEncounter{
		ID:      "enc-bad",
		Species: "python",
		Level:   9,
	}, nil)
	if err == nil {
		t.Fatal("expected invalid wild level to fail")
	}
	domainErr, ok := AsDomainError(err)
	if !ok || domainErr.Code != http.StatusBadRequest {
		t.Fatalf("expected bad request for invalid wild level, got %v", err)
	}
}

func TestServiceCreateWildBattle_NormalizesCppTermKey(t *testing.T) {
	battleStore := &fakeBattleStore{}
	presenceStore := &fakePresenceStore{status: map[string]string{}}
	service := NewService(ServiceConfig{
		BattleStore:   battleStore,
		PresenceStore: presenceStore,
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSide("p1", "A"),
		}},
		CompleteStore: &fakeCompletionStore{},
		RosterSize:    1,
		EloKFactor:    32,
	})

	created, err := service.CreateWildBattle(context.Background(), "p1", WildEncounter{
		ID:      "enc-cpp",
		Species: "C++",
		Level:   3,
	}, nil)
	if err != nil {
		t.Fatalf("create wild battle failed: %v", err)
	}
	if len(created.PlayerB.Terms) != 1 {
		t.Fatalf("expected exactly one wild term, got %d", len(created.PlayerB.Terms))
	}
	if created.PlayerB.Terms[0].TermKey != "cpp" {
		t.Fatalf("expected cpp term key, got %q", created.PlayerB.Terms[0].TermKey)
	}
}

func TestServiceSelectActiveTerm_VoluntarySwitchPassesTurn(t *testing.T) {
	battleStore := &fakeBattleStore{}
	presenceStore := &fakePresenceStore{status: map[string]string{}}
	service := NewService(ServiceConfig{
		BattleStore:   battleStore,
		PresenceStore: presenceStore,
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSideWithTwoTerms("p1", "A"),
			"p2": testSide("p2", "B"),
		}},
		CompleteStore: &fakeCompletionStore{},
		RosterSize:    1,
		EloKFactor:    32,
	})

	created, err := service.CreateBattle(context.Background(), "p1", "p2", nil, nil)
	if err != nil {
		t.Fatalf("create battle failed: %v", err)
	}

	updated, err := service.SelectActiveTerm(context.Background(), created.BattleID, "p1", "term-p1-2")
	if err != nil {
		t.Fatalf("select active term failed: %v", err)
	}
	if updated.PlayerA.ActiveTermIndex != 1 {
		t.Fatalf("expected p1 active term index 1, got %d", updated.PlayerA.ActiveTermIndex)
	}
	if updated.TurnPlayerID != "p2" {
		t.Fatalf("expected turn to pass to p2, got %s", updated.TurnPlayerID)
	}
	if updated.PendingSwitchFor != nil {
		t.Fatalf("expected no pending switch after voluntary switch")
	}
}

func TestServiceSelectActiveTerm_VoluntarySwitchOutOfTurnRejected(t *testing.T) {
	battleStore := &fakeBattleStore{}
	presenceStore := &fakePresenceStore{status: map[string]string{}}
	service := NewService(ServiceConfig{
		BattleStore:   battleStore,
		PresenceStore: presenceStore,
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSideWithTwoTerms("p1", "A"),
			"p2": testSideWithTwoTerms("p2", "B"),
		}},
		CompleteStore: &fakeCompletionStore{},
		RosterSize:    1,
		EloKFactor:    32,
	})

	created, err := service.CreateBattle(context.Background(), "p1", "p2", nil, nil)
	if err != nil {
		t.Fatalf("create battle failed: %v", err)
	}

	_, err = service.SelectActiveTerm(context.Background(), created.BattleID, "p2", "term-p2-2")
	if err == nil {
		t.Fatalf("expected out-of-turn switch to fail")
	}
	domainErr, ok := AsDomainError(err)
	if !ok || domainErr.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden error, got %v", err)
	}
}

func TestServiceSelectActiveTerm_WildFollowUpResolvesAfterResponse(t *testing.T) {
	battleStore := &fakeBattleStore{}
	presenceStore := &fakePresenceStore{status: map[string]string{}}
	service := NewService(ServiceConfig{
		BattleStore:   battleStore,
		PresenceStore: presenceStore,
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSideWithTwoTerms("p1", "A"),
		}},
		CompleteStore: &fakeCompletionStore{},
		RosterSize:    1,
		EloKFactor:    32,
	})

	created, err := service.CreateWildBattle(context.Background(), "p1", WildEncounter{
		ID:      "enc-switch",
		Species: "python",
		Level:   2,
	}, nil)
	if err != nil {
		t.Fatalf("create wild battle failed: %v", err)
	}

	updated, err := service.SelectActiveTerm(context.Background(), created.BattleID, "p1", "term-p1-2")
	if err != nil {
		t.Fatalf("select active term failed: %v", err)
	}
	if updated.TurnPlayerID != "wild:enc-switch" {
		t.Fatalf("expected select response to pass turn to wild side, got %s", updated.TurnPlayerID)
	}

	latest, err := service.GetBattle(context.Background(), created.BattleID)
	if err != nil {
		t.Fatalf("get battle failed: %v", err)
	}
	if latest.TurnPlayerID != "p1" {
		t.Fatalf("expected persisted state to resolve wild follow-up back to p1, got %s", latest.TurnPlayerID)
	}
}

func TestServiceForfeitWildBattleReturnsPlayerOnline(t *testing.T) {
	battleStore := &fakeBattleStore{}
	presenceStore := &fakePresenceStore{status: map[string]string{}}
	completionStore := &fakeCompletionStore{}
	service := NewService(ServiceConfig{
		BattleStore:   battleStore,
		PresenceStore: presenceStore,
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSide("p1", "A"),
		}},
		CompleteStore: completionStore,
		RosterSize:    1,
		EloKFactor:    32,
	})

	created, err := service.CreateWildBattle(context.Background(), "p1", WildEncounter{
		ID:      "enc-2",
		Species: "python",
		Level:   2,
	}, nil)
	if err != nil {
		t.Fatalf("create wild battle failed: %v", err)
	}

	finished, err := service.Forfeit(context.Background(), created.BattleID, "p1")
	if err != nil {
		t.Fatalf("forfeit failed: %v", err)
	}
	if finished.Status != BattleStatusCompleted {
		t.Fatalf("expected completed battle status, got %s", finished.Status)
	}
	if finished.WinnerPlayerID == nil || *finished.WinnerPlayerID != "wild:enc-2" {
		t.Fatalf("expected wild side to win on player forfeit")
	}
	if got := presenceStore.status["p1"]; got != "ONLINE" {
		t.Fatalf("expected forfeiting player p1 to return ONLINE, got %q", got)
	}
	if completionStore.calls != 0 {
		t.Fatalf("wild battle completion should not persist pvp completion record, got %d", completionStore.calls)
	}
}

func TestServiceSubmitMove_WildFollowUpBroadcastsSecondSnapshot(t *testing.T) {
	battleStore := &fakeBattleStore{}
	presenceStore := &fakePresenceStore{status: map[string]string{}}
	completionStore := &fakeCompletionStore{}
	broadcaster := &fakeBroadcaster{}
	service := NewService(ServiceConfig{
		BattleStore:   battleStore,
		PresenceStore: presenceStore,
		RosterStore: &fakeRosterStore{sides: map[string]BattleSideState{
			"p1": testSide("p1", "A"),
		}},
		CompleteStore: completionStore,
		Broadcaster:   broadcaster,
		RosterSize:    1,
		EloKFactor:    32,
	})

	created, err := service.CreateWildBattle(context.Background(), "p1", WildEncounter{
		ID:      "enc-bcast",
		Species: "python",
		Level:   2,
	}, nil)
	if err != nil {
		t.Fatalf("create wild battle failed: %v", err)
	}

	broadcaster.versions = nil
	broadcaster.turnPlayers = nil

	updated, err := service.SubmitMove(context.Background(), created.BattleID, "p1", "hit")
	if err != nil {
		t.Fatalf("submit move failed: %v", err)
	}
	if updated.TurnPlayerID != "wild:enc-bcast" {
		t.Fatalf("expected submit response to return pre-wild snapshot turn, got %s", updated.TurnPlayerID)
	}
	if len(broadcaster.versions) != 2 {
		t.Fatalf("expected exactly two broadcasts for submit+wild follow-up, got %d", len(broadcaster.versions))
	}
	if broadcaster.versions[0] >= broadcaster.versions[1] {
		t.Fatalf("expected strictly increasing versions, got %v", broadcaster.versions)
	}
	if broadcaster.turnPlayers[0] != "wild:enc-bcast" {
		t.Fatalf("expected first broadcast to pass turn to wild side, got %s", broadcaster.turnPlayers[0])
	}
	if broadcaster.turnPlayers[1] != "p1" {
		t.Fatalf("expected second broadcast to resolve back to player turn, got %s", broadcaster.turnPlayers[1])
	}
}
