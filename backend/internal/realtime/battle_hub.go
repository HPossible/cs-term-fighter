package realtime

import (
	"sync"

	"cs-term-fighter/backend/internal/battle"
	"github.com/gorilla/websocket"
)

type Envelope struct {
	Type  string `json:"type"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

type BattleHub struct {
	mu    sync.RWMutex
	rooms map[string]map[*websocket.Conn]struct{}
}

func NewBattleHub() *BattleHub {
	return &BattleHub{rooms: make(map[string]map[*websocket.Conn]struct{})}
}

func (h *BattleHub) Add(battleID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[battleID] == nil {
		h.rooms[battleID] = make(map[*websocket.Conn]struct{})
	}
	h.rooms[battleID][conn] = struct{}{}
}

func (h *BattleHub) Remove(battleID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	room, ok := h.rooms[battleID]
	if !ok {
		return
	}
	delete(room, conn)
	if len(room) == 0 {
		delete(h.rooms, battleID)
	}
}

func (h *BattleHub) BroadcastSnapshot(state *battle.BattleState) {
	h.mu.RLock()
	room := h.rooms[state.BattleID]
	conns := make([]*websocket.Conn, 0, len(room))
	for conn := range room {
		conns = append(conns, conn)
	}
	h.mu.RUnlock()

	for _, conn := range conns {
		if err := conn.WriteJSON(Envelope{Type: "battle_snapshot", Data: state}); err != nil {
			_ = conn.Close()
			h.Remove(state.BattleID, conn)
		}
	}
}
