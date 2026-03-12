package battle

import (
	"fmt"
	"strings"
	"time"
)

type BattleStatus string

const (
	BattleStatusOngoing   BattleStatus = "ONGOING"
	BattleStatusCompleted BattleStatus = "COMPLETED"
)

type BattleMove struct {
	MoveID    string             `json:"moveId"`
	Name      string             `json:"name"`
	Slot      int                `json:"slot,omitempty"`
	Power     int                `json:"power"`
	Accuracy  int                `json:"accuracy"`
	Remaining int                `json:"remaining"`
	Effects   []BattleMoveEffect `json:"effects,omitempty"`
}

type BattleMoveEffect struct {
	Type             string `json:"type"`
	Amount           int    `json:"amount,omitempty"`
	Duration         int    `json:"duration,omitempty"`
	RequiredPrevSlot int    `json:"requiredPrevSlot,omitempty"`
	BonusDamage      int    `json:"bonusDamage,omitempty"`
	BonusPerStack    int    `json:"bonusPerStack,omitempty"`
	MaxStacks        int    `json:"maxStacks,omitempty"`
	Multiplier       int    `json:"multiplier,omitempty"`
	MaxMultiplier    int    `json:"maxMultiplier,omitempty"`
	UniqueStatusKey  string `json:"uniqueStatusKey,omitempty"`
	Sequence         []int  `json:"sequence,omitempty"`
}

type BattlePoisonState struct {
	Sequence  []int  `json:"sequence,omitempty"`
	Index     int    `json:"index,omitempty"`
	SourceKey string `json:"sourceKey,omitempty"`
}

type BattleTermVolatileState struct {
	LastSuccessfulMoveSlot int                 `json:"lastSuccessfulMoveSlot,omitempty"`
	LastMoveHit            bool                `json:"lastMoveHit,omitempty"`
	NextDamageMultiplier   int                 `json:"nextDamageMultiplier,omitempty"`
	RoutineStacks          int                 `json:"routineStacks,omitempty"`
	PreviousTurnStartHP    int                 `json:"previousTurnStartHp,omitempty"`
	CurrentTurnStartHP     int                 `json:"currentTurnStartHp,omitempty"`
	Poisons                []BattlePoisonState `json:"poisons,omitempty"`
}

type BattleTermState struct {
	OwnedTermID string                  `json:"ownedTermId"`
	Name        string                  `json:"name"`
	Nickname    string                  `json:"nickname,omitempty"`
	TermKey     string                  `json:"termKey,omitempty"`
	Rarity      string                  `json:"rarity,omitempty"`
	ImageURL    string                  `json:"imageUrl,omitempty"`
	Level       int                     `json:"level"`
	XP          int                     `json:"xp"`
	HP          int                     `json:"hp"`
	MaxHP       int                     `json:"maxHp"`
	Power       int                     `json:"power"`
	Fainted     bool                    `json:"fainted"`
	Moves       []BattleMove            `json:"moves"`
	Volatile    BattleTermVolatileState `json:"volatile,omitempty"`
}

type BattleSideState struct {
	PlayerID            string            `json:"playerId"`
	Username            string            `json:"username"`
	StartingElo         int               `json:"startingElo"`
	CurrentElo          int               `json:"currentElo"`
	Terms               []BattleTermState `json:"terms"`
	ActiveTermIndex     int               `json:"activeTermIndex"`
	ParticipatedTermIDs []string          `json:"participatedTermIds,omitempty"`
}

type BattleEvent struct {
	Type          string `json:"type"`
	Message       string `json:"message"`
	ActorPlayerID string `json:"actorPlayerId,omitempty"`
	Turn          int    `json:"turn"`
	OccurredAt    string `json:"occurredAt"`
}

type BattleState struct {
	BattleID         string          `json:"battleId"`
	Status           BattleStatus    `json:"status"`
	Turn             int             `json:"turn"`
	TurnPlayerID     string          `json:"turnPlayerId"`
	PlayerA          BattleSideState `json:"playerA"`
	PlayerB          BattleSideState `json:"playerB"`
	PendingSwitchFor *string         `json:"pendingSwitchFor,omitempty"`
	WinnerPlayerID   *string         `json:"winnerPlayerId,omitempty"`
	Events           []BattleEvent   `json:"events"`
	CreatedAt        string          `json:"createdAt"`
	UpdatedAt        string          `json:"updatedAt"`
	Version          int64           `json:"version"`
}

type WildCatalogTerm struct {
	TermKey string `json:"termKey"`
	Name    string `json:"name"`
	Rarity  string `json:"rarity,omitempty"`
}

func (b *BattleState) SideForPlayer(playerID string) (*BattleSideState, *BattleSideState, error) {
	if b.PlayerA.PlayerID == playerID {
		return &b.PlayerA, &b.PlayerB, nil
	}
	if b.PlayerB.PlayerID == playerID {
		return &b.PlayerB, &b.PlayerA, nil
	}
	return nil, nil, fmt.Errorf("player is not in this battle")
}

func (b *BattleState) AppendEvent(eventType, actor, message string) {
	b.Events = append(b.Events, BattleEvent{
		Type:          eventType,
		Message:       message,
		ActorPlayerID: actor,
		Turn:          b.Turn,
		OccurredAt:    time.Now().UTC().Format(time.RFC3339),
	})
}

func (side *BattleSideState) ActiveTerm() *BattleTermState {
	if side.ActiveTermIndex < 0 || side.ActiveTermIndex >= len(side.Terms) {
		return nil
	}
	return &side.Terms[side.ActiveTermIndex]
}

func (side *BattleSideState) HasAvailableTerms() bool {
	for i := range side.Terms {
		if !side.Terms[i].Fainted && side.Terms[i].HP > 0 {
			return true
		}
	}
	return false
}

func (side *BattleSideState) FirstAvailableTermIndex() int {
	for i := range side.Terms {
		if !side.Terms[i].Fainted && side.Terms[i].HP > 0 {
			return i
		}
	}
	return -1
}

func (side *BattleSideState) MarkParticipatedTerm(termID string) {
	termID = strings.TrimSpace(termID)
	if termID == "" {
		return
	}
	for _, id := range side.ParticipatedTermIDs {
		if id == termID {
			return
		}
	}
	side.ParticipatedTermIDs = append(side.ParticipatedTermIDs, termID)
}

func (side *BattleSideState) ParticipatingTerms() []string {
	if len(side.ParticipatedTermIDs) == 0 {
		active := side.ActiveTerm()
		if active == nil || strings.TrimSpace(active.OwnedTermID) == "" {
			return nil
		}
		return []string{active.OwnedTermID}
	}
	out := make([]string, 0, len(side.ParticipatedTermIDs))
	for _, id := range side.ParticipatedTermIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		out = append(out, id)
	}
	return out
}
