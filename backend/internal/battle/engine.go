package battle

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
)

func MoveHits(seed string, turn int, actorID, moveID string, accuracy int) bool {
	if accuracy >= 100 {
		return true
	}
	if accuracy <= 0 {
		return false
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(fmt.Sprintf("%s:%d:%s:%s", seed, turn, actorID, moveID)))
	roll := int(h.Sum32()%100) + 1
	return roll <= accuracy
}

func CalculateDamage(_ *BattleTermState, _ *BattleTermState, move BattleMove) int {
	if move.Power < 0 {
		return 0
	}
	return move.Power
}

func DecodeMoves(raw []byte) []BattleMove {
	moves := make([]BattleMove, 0, 4)

	var objMoves []struct {
		ID       string             `json:"id"`
		MoveID   string             `json:"moveId"`
		Name     string             `json:"name"`
		Slot     int                `json:"slot"`
		Power    int                `json:"power"`
		Accuracy int                `json:"accuracy"`
		PP       int                `json:"pp"`
		Effects  []BattleMoveEffect `json:"effects"`
	}
	if err := json.Unmarshal(raw, &objMoves); err == nil && len(objMoves) > 0 {
		for i, m := range objMoves {
			if i >= 4 {
				break
			}
			moveID := m.MoveID
			if moveID == "" {
				moveID = m.ID
			}
			if moveID == "" {
				moveID = fmt.Sprintf("move-%d", i+1)
			}
			name := m.Name
			if name == "" {
				name = moveID
			}
			acc := m.Accuracy
			if acc <= 0 {
				acc = 100
			}
			pp := m.PP
			if pp <= 0 {
				pp = defaultPPForSlot(i + 1)
			}
			slot := m.Slot
			if slot <= 0 {
				slot = i + 1
			}
			moves = append(moves, BattleMove{
				MoveID:    moveID,
				Name:      name,
				Slot:      slot,
				Power:     max(0, m.Power),
				Accuracy:  acc,
				Remaining: pp,
				Effects:   m.Effects,
			})
		}
		return moves
	}

	var stringMoves []string
	if err := json.Unmarshal(raw, &stringMoves); err == nil && len(stringMoves) > 0 {
		for i, name := range stringMoves {
			if i >= 4 {
				break
			}
			id := name
			if id == "" {
				id = fmt.Sprintf("move-%d", i+1)
			}
			moves = append(moves, BattleMove{
				MoveID:    id,
				Name:      name,
				Slot:      i + 1,
				Power:     35,
				Accuracy:  100,
				Remaining: defaultPPForSlot(i + 1),
			})
		}
		return moves
	}

	return []BattleMove{
		{MoveID: "basic-hit", Name: "Basic Hit", Slot: 1, Power: 35, Accuracy: 100, Remaining: defaultPPForSlot(1)},
		{MoveID: "basic-rush", Name: "Basic Rush", Slot: 2, Power: 30, Accuracy: 100, Remaining: defaultPPForSlot(2)},
		{MoveID: "basic-jolt", Name: "Basic Jolt", Slot: 3, Power: 25, Accuracy: 98, Remaining: defaultPPForSlot(3)},
		{MoveID: "basic-guard", Name: "Basic Guard", Slot: 4, Power: 20, Accuracy: 96, Remaining: defaultPPForSlot(4)},
	}
}
