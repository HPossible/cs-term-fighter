package battle

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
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

func CalculateDamage(attacker, defender *BattleTermState, move BattleMove) int {
	base := float64(move.Power) + float64(attacker.Power)*0.35 - float64(defender.Power)*0.20
	return max(1, int(math.Floor(base)))
}

func DecodeMoves(raw []byte) []BattleMove {
	moves := make([]BattleMove, 0, 4)

	var objMoves []struct {
		ID       string `json:"id"`
		MoveID   string `json:"moveId"`
		Name     string `json:"name"`
		Power    int    `json:"power"`
		Accuracy int    `json:"accuracy"`
		PP       int    `json:"pp"`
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
			power := m.Power
			if power <= 0 {
				power = 35
			}
			acc := m.Accuracy
			if acc <= 0 {
				acc = 100
			}
			pp := m.PP
			if pp <= 0 {
				pp = 20
			}
			moves = append(moves, BattleMove{
				MoveID:    moveID,
				Name:      name,
				Power:     power,
				Accuracy:  acc,
				Remaining: pp,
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
				Power:     35,
				Accuracy:  100,
				Remaining: 20,
			})
		}
		return moves
	}

	return []BattleMove{
		{MoveID: "basic-hit", Name: "Basic Hit", Power: 35, Accuracy: 100, Remaining: 30},
	}
}
