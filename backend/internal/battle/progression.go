package battle

import (
	"fmt"
	"hash/fnv"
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

func GenerateTermStats(termSeed string, level int) TermStatBlock {
	level = ClampLevel(level)
	seed := strings.TrimSpace(termSeed)
	if seed == "" {
		seed = "term"
	}

	hpMin := 40 * level
	hpMax := 50 * level
	powerBase := seededRange(fmt.Sprintf("%s:l%d:power-base", seed, level), 5, 15)
	powerLevelFactor := seededRange(fmt.Sprintf("%s:l%d:power-level-factor", seed, level), 10, 15)

	return TermStatBlock{
		MaxHP: seededRange(fmt.Sprintf("%s:l%d:hp", seed, level), hpMin, hpMax),
		Power: powerBase + powerLevelFactor*level,
	}
}

func ScaleMovesForLevel(termSeed string, level int, base []BattleMove) []BattleMove {
	level = ClampLevel(level)
	if len(base) == 0 {
		base = []BattleMove{{MoveID: "basic-hit", Name: "Basic Hit"}}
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

		baseAcc := seededRange(fmt.Sprintf("%s:l%d:%s:acc-base", termSeed, level, moveID), 50, 60)
		levelBonus := seededRange(fmt.Sprintf("%s:l%d:%s:acc-level-bonus", termSeed, level, moveID), 3, 8)
		acc := baseAcc + levelBonus*level
		if acc > 100 {
			acc = 100
		}
		basePower := seededRange(fmt.Sprintf("%s:l%d:%s:move-power-base", termSeed, level, moveID), 5, 15)
		levelPower := seededRange(fmt.Sprintf("%s:l%d:%s:move-power-level-factor", termSeed, level, moveID), 10, 15)
		movePower := basePower + levelPower*level

		out = append(out, BattleMove{
			MoveID:    moveID,
			Name:      name,
			Power:     movePower,
			Accuracy:  acc,
			Remaining: level + 1,
		})
	}
	return out
}

func seededRange(seed string, minValue int, maxValue int) int {
	if minValue > maxValue {
		minValue, maxValue = maxValue, minValue
	}
	if minValue == maxValue {
		return minValue
	}
	span := maxValue - minValue + 1
	if span <= 1 {
		return minValue
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	return minValue + int(h.Sum32()%uint32(span))
}
