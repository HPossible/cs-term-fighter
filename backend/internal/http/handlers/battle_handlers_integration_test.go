package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cs-term-fighter/backend/internal/battle"
	"cs-term-fighter/backend/internal/http/middleware"
	"cs-term-fighter/backend/internal/session"
)

type recordingBattleService struct {
	getBattleState *battle.BattleState

	lastGetBattleID             string
	lastSelectBattleID          string
	lastSelectPlayerID          string
	lastSelectTermID            string
	lastForfeitBattleID         string
	lastForfeitPlayerID         string
	lastCreateWildPlayerID      string
	lastCreateWildEncounter     battle.WildEncounter
	lastCreateWildSelectedTerms []string
}

func (s *recordingBattleService) CreateBattle(_ context.Context, _, _ string, _ []string, _ []string) (*battle.BattleState, error) {
	return &battle.BattleState{BattleID: "dev-battle", Status: battle.BattleStatusOngoing}, nil
}

func (s *recordingBattleService) CreateWildBattle(_ context.Context, playerID string, encounter battle.WildEncounter, selectedTermIDs []string) (*battle.BattleState, error) {
	s.lastCreateWildPlayerID = playerID
	s.lastCreateWildEncounter = encounter
	s.lastCreateWildSelectedTerms = append([]string(nil), selectedTermIDs...)
	return &battle.BattleState{BattleID: "wild-battle", Status: battle.BattleStatusOngoing}, nil
}

func (s *recordingBattleService) ListDevBattleUsers(_ context.Context, _ int) ([]battle.BattleReadyUser, error) {
	return nil, nil
}

func (s *recordingBattleService) GetBattle(_ context.Context, battleID string) (*battle.BattleState, error) {
	s.lastGetBattleID = battleID
	if s.getBattleState != nil {
		return s.getBattleState, nil
	}
	return &battle.BattleState{}, nil
}

func (s *recordingBattleService) SubmitMove(_ context.Context, _, _, _ string) (*battle.BattleState, error) {
	return &battle.BattleState{}, nil
}

func (s *recordingBattleService) SelectActiveTerm(_ context.Context, battleID string, playerID string, termID string) (*battle.BattleState, error) {
	s.lastSelectBattleID = battleID
	s.lastSelectPlayerID = playerID
	s.lastSelectTermID = termID
	return &battle.BattleState{}, nil
}

func (s *recordingBattleService) Forfeit(_ context.Context, battleID string, playerID string) (*battle.BattleState, error) {
	s.lastForfeitBattleID = battleID
	s.lastForfeitPlayerID = playerID
	return &battle.BattleState{}, nil
}

type battleIntegrationSessionStore struct {
	value *session.UserSession
}

func (s *battleIntegrationSessionStore) Get(_ context.Context, _ string) (*session.UserSession, error) {
	return s.value, nil
}

type noopInventoryStore struct{}

func (noopInventoryStore) ListOwnedTerms(_ context.Context, _ string) ([]battle.BattleTermState, error) {
	return []battle.BattleTermState{}, nil
}

func (noopInventoryStore) ListWildCatalogTerms(_ context.Context) ([]battle.WildCatalogTerm, error) {
	return []battle.WildCatalogTerm{}, nil
}

func performAuthenticatedHandlerRequest(userID string, handler http.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	store := &battleIntegrationSessionStore{
		value: &session.UserSession{
			UserID:   userID,
			Username: "test-user",
		},
	}
	req.AddCookie(&http.Cookie{Name: session.CookieName, Value: "token-1"})
	rec := httptest.NewRecorder()
	middleware.AttachSessionUser(store, http.HandlerFunc(handler)).ServeHTTP(rec, req)
	return rec
}

func TestHandleGetBattle_ForbidsUserOutsideBattle(t *testing.T) {
	service := &recordingBattleService{
		getBattleState: &battle.BattleState{
			BattleID: "battle-1",
			PlayerA:  battle.BattleSideState{PlayerID: "u-a"},
			PlayerB:  battle.BattleSideState{PlayerID: "u-b"},
		},
	}
	h := NewBattleHandlers(service, noopInventoryStore{}, true)

	req := httptest.NewRequest(http.MethodGet, "/api/battles/battle-1", nil)
	req.SetPathValue("battleId", "battle-1")
	rec := performAuthenticatedHandlerRequest("u-c", h.HandleGetBattle, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "user is not in this battle") {
		t.Fatalf("expected membership error, got %s", rec.Body.String())
	}
	if service.lastGetBattleID != "battle-1" {
		t.Fatalf("expected get battle id to be forwarded, got %q", service.lastGetBattleID)
	}
}

func TestHandleGetBattle_ReturnsStateForParticipant(t *testing.T) {
	service := &recordingBattleService{
		getBattleState: &battle.BattleState{
			BattleID: "battle-2",
			PlayerA:  battle.BattleSideState{PlayerID: "u-a"},
			PlayerB:  battle.BattleSideState{PlayerID: "u-b"},
		},
	}
	h := NewBattleHandlers(service, noopInventoryStore{}, true)

	req := httptest.NewRequest(http.MethodGet, "/api/battles/battle-2", nil)
	req.SetPathValue("battleId", "battle-2")
	rec := performAuthenticatedHandlerRequest("u-a", h.HandleGetBattle, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"battleId":"battle-2"`) {
		t.Fatalf("expected battle id in payload, got %s", rec.Body.String())
	}
}

func TestHandleSelectActiveTerm_UsesAuthenticatedUser(t *testing.T) {
	service := &recordingBattleService{}
	h := NewBattleHandlers(service, noopInventoryStore{}, true)

	req := httptest.NewRequest(http.MethodPost, "/api/battles/battle-3/select-active-term", strings.NewReader(`{"termId":"term-9"}`))
	req.SetPathValue("battleId", "battle-3")
	rec := performAuthenticatedHandlerRequest("u-a", h.HandleSelectActiveTerm, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if service.lastSelectBattleID != "battle-3" || service.lastSelectPlayerID != "u-a" || service.lastSelectTermID != "term-9" {
		t.Fatalf("unexpected select args: battle=%q player=%q term=%q", service.lastSelectBattleID, service.lastSelectPlayerID, service.lastSelectTermID)
	}
}

func TestHandleForfeit_UsesAuthenticatedUser(t *testing.T) {
	service := &recordingBattleService{}
	h := NewBattleHandlers(service, noopInventoryStore{}, true)

	req := httptest.NewRequest(http.MethodPost, "/api/battles/battle-4/forfeit", strings.NewReader(`{}`))
	req.SetPathValue("battleId", "battle-4")
	rec := performAuthenticatedHandlerRequest("u-b", h.HandleForfeit, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if service.lastForfeitBattleID != "battle-4" || service.lastForfeitPlayerID != "u-b" {
		t.Fatalf("unexpected forfeit args: battle=%q player=%q", service.lastForfeitBattleID, service.lastForfeitPlayerID)
	}
}

func TestHandleCreateDevWildBattle_ForwardsEncounterAndSelectedTerms(t *testing.T) {
	service := &recordingBattleService{}
	h := NewBattleHandlers(service, noopInventoryStore{}, true)

	req := httptest.NewRequest(http.MethodPost, "/api/dev/wild-battles", strings.NewReader(`{
		"encounterId":"enc-22",
		"species":"python",
		"level":3,
		"selectedTermIds":["term-a","term-b"]
	}`))
	rec := performAuthenticatedHandlerRequest("u-a", h.HandleCreateDevWildBattle, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
	if service.lastCreateWildPlayerID != "u-a" {
		t.Fatalf("expected authenticated user to be forwarded, got %q", service.lastCreateWildPlayerID)
	}
	if service.lastCreateWildEncounter.ID != "enc-22" || service.lastCreateWildEncounter.Species != "python" || service.lastCreateWildEncounter.Level != 3 {
		t.Fatalf("unexpected encounter payload: %#v", service.lastCreateWildEncounter)
	}
	if len(service.lastCreateWildSelectedTerms) != 2 || service.lastCreateWildSelectedTerms[0] != "term-a" || service.lastCreateWildSelectedTerms[1] != "term-b" {
		t.Fatalf("unexpected selected term ids: %#v", service.lastCreateWildSelectedTerms)
	}
}
