package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"cs-term-fighter/backend/internal/battle"
	"cs-term-fighter/backend/internal/http/middleware"
)

type BattleHandlers struct {
	Service interface {
		CreateBattle(ctx context.Context, playerAID string, playerBID string, playerATermIDs []string, playerBTermIDs []string) (*battle.BattleState, error)
		CreateWildBattle(ctx context.Context, playerID string, encounter battle.WildEncounter, selectedTermIDs []string) (*battle.BattleState, error)
		ListDevBattleUsers(ctx context.Context, limit int) ([]battle.BattleReadyUser, error)
		GetBattle(ctx context.Context, battleID string) (*battle.BattleState, error)
		SubmitMove(ctx context.Context, battleID string, playerID string, moveID string) (*battle.BattleState, error)
		SelectActiveTerm(ctx context.Context, battleID string, playerID string, termID string) (*battle.BattleState, error)
		Forfeit(ctx context.Context, battleID string, playerID string) (*battle.BattleState, error)
	}
	InventoryStore interface {
		ListOwnedTerms(ctx context.Context, userID string) ([]battle.BattleTermState, error)
		ListWildCatalogTerms(ctx context.Context) ([]battle.WildCatalogTerm, error)
	}
	DevMode bool
}

type createBattleRequest struct {
	PlayerAID     string   `json:"playerAId"`
	PlayerBID     string   `json:"playerBId"`
	PlayerATermIDs []string `json:"playerATermIds"`
	PlayerBTermIDs []string `json:"playerBTermIds"`
}

type submitActionRequest struct {
	ActionType string `json:"actionType"`
	MoveID     string `json:"moveId"`
}

type selectTermRequest struct {
	TermID string `json:"termId"`
}

type forfeitRequest struct {
}

type createWildBattleRequest struct {
	EncounterID     string   `json:"encounterId"`
	Species         string   `json:"species"`
	Level           int      `json:"level"`
	SelectedTermIDs []string `json:"selectedTermIds"`
}

func NewBattleHandlers(service interface {
	CreateBattle(ctx context.Context, playerAID string, playerBID string, playerATermIDs []string, playerBTermIDs []string) (*battle.BattleState, error)
	CreateWildBattle(ctx context.Context, playerID string, encounter battle.WildEncounter, selectedTermIDs []string) (*battle.BattleState, error)
	ListDevBattleUsers(ctx context.Context, limit int) ([]battle.BattleReadyUser, error)
	GetBattle(ctx context.Context, battleID string) (*battle.BattleState, error)
	SubmitMove(ctx context.Context, battleID string, playerID string, moveID string) (*battle.BattleState, error)
	SelectActiveTerm(ctx context.Context, battleID string, playerID string, termID string) (*battle.BattleState, error)
	Forfeit(ctx context.Context, battleID string, playerID string) (*battle.BattleState, error)
}, inventoryStore interface {
	ListOwnedTerms(ctx context.Context, userID string) ([]battle.BattleTermState, error)
	ListWildCatalogTerms(ctx context.Context) ([]battle.WildCatalogTerm, error)
}, devMode bool) *BattleHandlers {
	return &BattleHandlers{
		Service:        service,
		InventoryStore: inventoryStore,
		DevMode:        devMode,
	}
}

func (h *BattleHandlers) HandleListInternalWildTerms(w http.ResponseWriter, r *http.Request) {
	if h.InventoryStore == nil {
		writeError(w, http.StatusInternalServerError, "inventory store is not configured")
		return
	}

	terms, err := h.InventoryStore.ListWildCatalogTerms(r.Context())
	if err != nil {
		writeBattleError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"terms": terms,
	})
}
func (h *BattleHandlers) HandleListDevBattleUsers(w http.ResponseWriter, r *http.Request) {
	if !h.DevMode {
		writeError(w, http.StatusForbidden, "dev battle user listing is disabled")
		return
	}

	limit := 32
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		if parsed > 100 {
			parsed = 100
		}
		limit = parsed
	}

	users, err := h.Service.ListDevBattleUsers(r.Context(), limit)
	if err != nil {
		writeBattleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users": users,
	})
}

func (h *BattleHandlers) HandleCreateDevBattle(w http.ResponseWriter, r *http.Request) {
	if !h.DevMode {
		writeError(w, http.StatusForbidden, "dev battle creation is disabled")
		return
	}

	var req createBattleRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	state, err := h.Service.CreateBattle(r.Context(), req.PlayerAID, req.PlayerBID, req.PlayerATermIDs, req.PlayerBTermIDs)
	if err != nil {
		writeBattleError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"battleId":  state.BattleID,
		"status":    string(state.Status),
		"entryType": "PVP",
	})
}

func (h *BattleHandlers) HandleGetBattle(w http.ResponseWriter, r *http.Request) {
	user, err := middleware.RequireAuthenticatedUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	state, err := h.Service.GetBattle(r.Context(), r.PathValue("battleId"))
	if err != nil {
		writeBattleError(w, err)
		return
	}
	if state.PlayerA.PlayerID != user.UserID && state.PlayerB.PlayerID != user.UserID {
		writeError(w, http.StatusForbidden, "user is not in this battle")
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (h *BattleHandlers) HandleSubmitAction(w http.ResponseWriter, r *http.Request) {
	battleID := r.PathValue("battleId")
	var req submitActionRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ActionType != "MOVE" {
		writeError(w, http.StatusBadRequest, "only MOVE actionType is supported in MVP")
		return
	}
	user, err := middleware.RequireAuthenticatedUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	state, err := h.Service.SubmitMove(r.Context(), battleID, user.UserID, req.MoveID)
	if err != nil {
		writeBattleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (h *BattleHandlers) HandleSelectActiveTerm(w http.ResponseWriter, r *http.Request) {
	battleID := r.PathValue("battleId")
	var req selectTermRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := middleware.RequireAuthenticatedUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	state, err := h.Service.SelectActiveTerm(r.Context(), battleID, user.UserID, req.TermID)
	if err != nil {
		writeBattleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (h *BattleHandlers) HandleForfeit(w http.ResponseWriter, r *http.Request) {
	battleID := r.PathValue("battleId")
	var req forfeitRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := middleware.RequireAuthenticatedUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	state, err := h.Service.Forfeit(r.Context(), battleID, user.UserID)
	if err != nil {
		writeBattleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (h *BattleHandlers) HandleCreateDevWildBattle(w http.ResponseWriter, r *http.Request) {
	if !h.DevMode {
		writeError(w, http.StatusForbidden, "dev battle creation is disabled")
		return
	}

	user, err := middleware.RequireAuthenticatedUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req createWildBattleRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	state, err := h.Service.CreateWildBattle(r.Context(), user.UserID, battle.WildEncounter{
		ID:      strings.TrimSpace(req.EncounterID),
		Species: strings.TrimSpace(req.Species),
		Level:   req.Level,
	}, req.SelectedTermIDs)
	if err != nil {
		writeBattleError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"battleId":  state.BattleID,
		"status":    string(state.Status),
		"entryType": "WILD",
	})
}

func (h *BattleHandlers) HandleGetInventory(w http.ResponseWriter, r *http.Request) {
	user, err := middleware.RequireAuthenticatedUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	if h.InventoryStore == nil {
		writeError(w, http.StatusInternalServerError, "inventory store is not configured")
		return
	}

	terms, err := h.InventoryStore.ListOwnedTerms(r.Context(), user.UserID)
	if err != nil {
		writeBattleError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"terms": terms,
	})
}

func writeBattleError(w http.ResponseWriter, err error) {
	if de, ok := battle.AsDomainError(err); ok {
		writeError(w, de.Code, de.Message)
		return
	}
	log.Printf("handler error: %v", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func readJSON(r *http.Request, out any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
