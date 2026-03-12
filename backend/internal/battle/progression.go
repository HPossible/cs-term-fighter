package battle

import (
	"fmt"
	"math"
	"strings"
)

const (
	MinTermLevel = 1
	MaxTermLevel = 5
	MaxTermXP    = 300
)

// XP required to advance from level A to level A+1.
func XPToNext(level int) int {
	level = ClampLevel(level)
	if level >= MaxTermLevel {
		return 0
	}
	return 10 * level * level
}

func XPThresholdForLevel(level int) int {
	level = ClampLevel(level)
	switch level {
	case 1:
		return 0
	case 2:
		return 10
	case 3:
		return 50
	case 4:
		return 140
	default:
		return MaxTermXP
	}
}

func ClampLevel(level int) int {
	if level < MinTermLevel {
		return MinTermLevel
	}
	if level > MaxTermLevel {
		return MaxTermLevel
	}
	return level
}

func ClampXP(xp int) int {
	if xp < 0 {
		return 0
	}
	if xp > MaxTermXP {
		return MaxTermXP
	}
	return xp
}

func LevelFromXP(xp int) int {
	xp = ClampXP(xp)
	switch {
	case xp >= XPThresholdForLevel(5):
		return 5
	case xp >= XPThresholdForLevel(4):
		return 4
	case xp >= XPThresholdForLevel(3):
		return 3
	case xp >= XPThresholdForLevel(2):
		return 2
	default:
		return 1
	}
}

func ApplyXPGain(currentXP int, gain int) (nextXP int, nextLevel int) {
	if gain < 0 {
		gain = 0
	}
	nextXP = ClampXP(currentXP + gain)
	nextLevel = LevelFromXP(nextXP)
	return nextXP, nextLevel
}

type TermStatBlock struct {
	MaxHP int
	Power int
}

// ScaleProgressionValue applies floor(base * 1.2^(level-1)).
func ScaleProgressionValue(base int, level int) int {
	if base <= 0 {
		return 0
	}
	level = ClampLevel(level)
	factor := math.Pow(1.2, float64(level-1))
	return int(math.Floor(float64(base) * factor))
}

func defaultDisplayPower(spec CatalogTermSpec) int {
	if len(spec.Moves) == 0 {
		return 0
	}
	total := 0
	count := 0
	for _, move := range spec.Moves {
		total += move.Damage
		count++
	}
	if count == 0 {
		return 0
	}
	return total / count
}

func GenerateTermStatsForTerm(termKey string, level int) TermStatBlock {
	level = ClampLevel(level)
	if spec, ok := LookupCatalogTerm(termKey); ok {
		return TermStatBlock{
			MaxHP: max(1, ScaleProgressionValue(spec.BaseHP, level)),
			Power: max(1, ScaleProgressionValue(defaultDisplayPower(spec), level)),
		}
	}

	// Fallback for unknown terms: deterministic but simple.
	return TermStatBlock{
		MaxHP: max(1, ScaleProgressionValue(100, level)),
		Power: max(1, ScaleProgressionValue(30, level)),
	}
}

func GenerateTermStats(termSeed string, level int) TermStatBlock {
	return GenerateTermStatsForTerm(termSeed, level)
}

func scaledEffectForLevel(effect BattleMoveEffect, level int) BattleMoveEffect {
	effect.Amount = ScaleProgressionValue(effect.Amount, level)
	effect.BonusDamage = ScaleProgressionValue(effect.BonusDamage, level)
	effect.BonusPerStack = ScaleProgressionValue(effect.BonusPerStack, level)
	if len(effect.Sequence) > 0 {
		next := make([]int, 0, len(effect.Sequence))
		for _, base := range effect.Sequence {
			next = append(next, ScaleProgressionValue(base, level))
		}
		effect.Sequence = next
	}
	return effect
}

func defaultPPForSlot(slot int) int {
	switch slot {
	case 1:
		return 3
	case 2:
		return 4
	case 3:
		return 10
	case 4:
		return 10
	default:
		return 10
	}
}

func catalogMovesForLevel(spec CatalogTermSpec, level int) []BattleMove {
	moves := make([]BattleMove, 0, len(spec.Moves))
	for idx, base := range spec.Moves {
		slot := base.Slot
		if slot <= 0 {
			slot = idx + 1
		}
		effects := make([]BattleMoveEffect, 0, len(base.Effects))
		for _, effect := range base.Effects {
			effects = append(effects, scaledEffectForLevel(effect, level))
		}
		moves = append(moves, BattleMove{
			MoveID:    strings.TrimSpace(base.MoveID),
			Name:      strings.TrimSpace(base.Name),
			Slot:      slot,
			Power:     ScaleProgressionValue(base.Damage, level),
			Accuracy:  max(1, base.Accuracy),
			Remaining: max(1, base.PP),
			Effects:   effects,
		})
	}
	return moves
}

func ScaleMovesForLevel(termSeed string, level int, base []BattleMove) []BattleMove {
	level = ClampLevel(level)
	if spec, ok := LookupCatalogTerm(termSeed); ok {
		return catalogMovesForLevel(spec, level)
	}

	if len(base) == 0 {
		base = []BattleMove{{MoveID: "basic-hit", Name: "Basic Hit", Slot: 1, Power: 35, Accuracy: 100, Remaining: 10}}
	}

	out := make([]BattleMove, 0, len(base))
	for i, move := range base {
		moveID := strings.TrimSpace(move.MoveID)
		if moveID == "" {
			moveID = fmt.Sprintf("move-%d", i+1)
		}
		name := strings.TrimSpace(move.Name)
		if name == "" {
			name = moveID
		}
		slot := move.Slot
		if slot <= 0 {
			slot = i + 1
		}
		acc := move.Accuracy
		if acc <= 0 {
			acc = 100
		}
		remaining := move.Remaining
		if remaining <= 0 {
			remaining = defaultPPForSlot(slot)
		}
		effects := make([]BattleMoveEffect, 0, len(move.Effects))
		for _, effect := range move.Effects {
			effects = append(effects, scaledEffectForLevel(effect, level))
		}
		out = append(out, BattleMove{
			MoveID:    moveID,
			Name:      name,
			Slot:      slot,
			Power:     ScaleProgressionValue(max(0, move.Power), level),
			Accuracy:  acc,
			Remaining: remaining,
			Effects:   effects,
		})
	}
	return out
}
