package realtime

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"cs-term-fighter/backend/internal/battle"
	"github.com/gorilla/websocket"
)

type BattleWSService interface {
	GetBattle(ctx context.Context, battleID string) (*battle.BattleState, error)
}

type BattleWSHandler struct {
	Service  BattleWSService
	Hub      *BattleHub
	Upgrader websocket.Upgrader
}

func NewBattleWSHandler(service BattleWSService, hub *BattleHub) *BattleWSHandler {
	return &BattleWSHandler{
		Service: service,
		Hub:     hub,
		Upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (h *BattleWSHandler) Handle(w http.ResponseWriter, r *http.Request) {
	battleID := r.PathValue("battleId")
	userID := r.URL.Query().Get("userId")

	state, err := h.Service.GetBattle(r.Context(), battleID)
	if err != nil {
		writeWSError(w, err)
		return
	}

	conn, err := h.Upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("websocket upgrade error: %v", err)
		return
	}

	h.Hub.Add(battleID, conn)
	defer func() {
		h.Hub.Remove(battleID, conn)
		_ = conn.Close()
	}()

	_ = conn.WriteJSON(Envelope{Type: "battle_snapshot", Data: state})
	if userID != "" {
		_ = conn.WriteJSON(Envelope{
			Type: "battle_event",
			Data: map[string]string{
				"type":    "CONNECTED",
				"message": "joined battle websocket",
				"userId":  userID,
			},
		})
	}

	for {
		var msg map[string]any
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		msgType, _ := msg["type"].(string)
		if msgType == "ping" {
			_ = conn.WriteJSON(Envelope{Type: "pong"})
		}
	}
}

func writeWSError(w http.ResponseWriter, err error) {
	if de, ok := battle.AsDomainError(err); ok {
		writeJSON(w, de.Code, map[string]string{"error": de.Message})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
