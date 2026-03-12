package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cs-term-fighter/backend/internal/battle"
)

type fakeService struct{}

type fakeInventoryStore struct{}

func (fakeInventoryStore) ListOwnedTerms(_ context.Context, _ string) ([]battle.BattleTermState, error) {
	return []battle.BattleTermState{}, nil
}

func (fakeInventoryStore) ListWildCatalogTerms(_ context.Context) ([]battle.WildCatalogTerm, error) {
	return []battle.WildCatalogTerm{
		{TermKey: "react", Name: "React", Rarity: "COMMON"},
		{TermKey: "claude", Name: "Claude", Rarity: "LEGENDARY"},
	}, nil
}

func (fakeService) CreateBattle(_ context.Context, _, _ string, _ []string, _ []string) (*battle.BattleState, error) {
	return &battle.BattleState{BattleID: "b1", Status: battle.BattleStatusOngoing}, nil
}
func (fakeService) CreateWildBattle(_ context.Context, _ string, _ battle.WildEncounter, _ []string) (*battle.BattleState, error) {
	return &battle.BattleState{BattleID: "bw1", Status: battle.BattleStatusOngoing}, nil
}
func (fakeService) ListDevBattleUsers(_ context.Context, _ int) ([]battle.BattleReadyUser, error) {
	return []battle.BattleReadyUser{
		{UserID: "u1", Username: "player1", Elo: 1200, TermCount: 3},
	}, nil
}
func (fakeService) GetBattle(_ context.Context, _ string) (*battle.BattleState, error) {
	return &battle.BattleState{}, nil
}
func (fakeService) SubmitMove(_ context.Context, _, _, _ string) (*battle.BattleState, error) {
	return &battle.BattleState{}, nil
}
func (fakeService) SelectActiveTerm(_ context.Context, _, _, _ string) (*battle.BattleState, error) {
	return &battle.BattleState{}, nil
}
func (fakeService) Forfeit(_ context.Context, _, _ string) (*battle.BattleState, error) {
	return &battle.BattleState{}, nil
}

func TestHandleCreateDevBattleDisabled(t *testing.T) {
	h := NewBattleHandlers(fakeService{}, fakeInventoryStore{}, false)
	req := httptest.NewRequest(http.MethodPost, "/api/dev/battles", strings.NewReader(`{"playerAId":"a","playerBId":"b"}`))
	rec := httptest.NewRecorder()

	h.HandleCreateDevBattle(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestHandleSubmitActionInvalidType(t *testing.T) {
	h := NewBattleHandlers(fakeService{}, fakeInventoryStore{}, true)
	req := httptest.NewRequest(http.MethodPost, "/api/battles/x/actions", strings.NewReader(`{"playerId":"a","actionType":"ITEM","moveId":"m"}`))
	req.SetPathValue("battleId", "x")
	rec := httptest.NewRecorder()

	h.HandleSubmitAction(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestHandleCreateDevWildBattle(t *testing.T) {
	h := NewBattleHandlers(fakeService{}, fakeInventoryStore{}, true)
	req := httptest.NewRequest(http.MethodPost, "/api/dev/wild-battles", strings.NewReader(`{"encounterId":"enc-1","species":"python"}`))
	rec := httptest.NewRecorder()

	h.HandleCreateDevWildBattle(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestHandleListDevBattleUsersDisabled(t *testing.T) {
	h := NewBattleHandlers(fakeService{}, fakeInventoryStore{}, false)
	req := httptest.NewRequest(http.MethodGet, "/api/dev/battle-users", nil)
	rec := httptest.NewRecorder()

	h.HandleListDevBattleUsers(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestHandleListDevBattleUsers(t *testing.T) {
	h := NewBattleHandlers(fakeService{}, fakeInventoryStore{}, true)
	req := httptest.NewRequest(http.MethodGet, "/api/dev/battle-users?limit=5", nil)
	rec := httptest.NewRecorder()

	h.HandleListDevBattleUsers(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"users"`) {
		t.Fatalf("expected users payload, got %s", rec.Body.String())
	}
}

func TestHandleSubmitActionRequiresAuth(t *testing.T) {
	h := NewBattleHandlers(fakeService{}, fakeInventoryStore{}, true)
	req := httptest.NewRequest(http.MethodPost, "/api/battles/x/actions", strings.NewReader(`{"actionType":"MOVE","moveId":"m"}`))
	req.SetPathValue("battleId", "x")
	rec := httptest.NewRecorder()

	h.HandleSubmitAction(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestHandleListInternalWildTerms(t *testing.T) {
	h := NewBattleHandlers(fakeService{}, fakeInventoryStore{}, true)
	req := httptest.NewRequest(http.MethodGet, "/api/internal/wild-terms", nil)
	rec := httptest.NewRecorder()

	h.HandleListInternalWildTerms(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"terms"`) || !strings.Contains(body, `"React"`) || !strings.Contains(body, `"Claude"`) {
		t.Fatalf("unexpected payload: %s", body)
	}
}
