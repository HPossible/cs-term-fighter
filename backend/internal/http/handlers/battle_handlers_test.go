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

func (fakeService) CreateBattle(_ context.Context, _, _ string) (*battle.BattleState, error) {
	return &battle.BattleState{BattleID: "b1", Status: battle.BattleStatusOngoing}, nil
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
	h := NewBattleHandlers(fakeService{}, false)
	req := httptest.NewRequest(http.MethodPost, "/api/dev/battles", strings.NewReader(`{"playerAId":"a","playerBId":"b"}`))
	rec := httptest.NewRecorder()

	h.HandleCreateDevBattle(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestHandleSubmitActionInvalidType(t *testing.T) {
	h := NewBattleHandlers(fakeService{}, true)
	req := httptest.NewRequest(http.MethodPost, "/api/battles/x/actions", strings.NewReader(`{"playerId":"a","actionType":"ITEM","moveId":"m"}`))
	req.SetPathValue("battleId", "x")
	rec := httptest.NewRecorder()

	h.HandleSubmitAction(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}
