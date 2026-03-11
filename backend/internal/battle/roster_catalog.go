package battle

import "strings"

const (
	EffectTypeHealFixed               = "HEAL_FIXED"
	EffectTypePoisonSequence          = "POISON_SEQUENCE"
	EffectTypeBonusIfPrevSlot         = "BONUS_IF_PREV_SLOT"
	EffectTypeGainRoutineStack        = "GAIN_ROUTINE_STACK"
	EffectTypeConsumeRoutineBonus     = "CONSUME_ROUTINE_BONUS"
	EffectTypeSetNextDamageMultiplier = "SET_NEXT_DAMAGE_MULTIPLIER"
	EffectTypeRollbackPrevTurnHP      = "ROLLBACK_PREV_TURN_HP"
	EffectTypeDrainFromDamage         = "DRAIN_FROM_DAMAGE"
)

type CatalogMoveSpec struct {
	MoveID   string
	Name     string
	Slot     int
	Damage   int
	PP       int
	Accuracy int
	Effects  []BattleMoveEffect
}

type CatalogTermSpec struct {
	TermKey string
	Name    string
	Rarity  string
	Role    string
	BaseHP  int
	Moves   []CatalogMoveSpec
}

var rosterCatalog = []CatalogTermSpec{
	{
		TermKey: "react",
		Name:    "React",
		Rarity:  "COMMON",
		Role:    "Attacker",
		BaseHP:  84,
		Moves: []CatalogMoveSpec{
			{MoveID: "react-u1", Name: "Component Crash", Slot: 1, Damage: 32, PP: 3, Accuracy: 80},
			{
				MoveID:   "react-u2",
				Name:     "Re-render Chain",
				Slot:     2,
				Damage:   30,
				PP:       4,
				Accuracy: 100,
				Effects: []BattleMoveEffect{
					{Type: EffectTypeBonusIfPrevSlot, RequiredPrevSlot: 2, BonusDamage: 20},
				},
			},
			{MoveID: "react-u3", Name: "Virtual DOM Hit", Slot: 3, Damage: 18, PP: 10, Accuracy: 98},
			{
				MoveID:   "react-u4",
				Name:     "Hot Reload",
				Slot:     4,
				Damage:   10,
				PP:       10,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeHealFixed, Amount: 12}},
			},
		},
	},
	{
		TermKey: "python",
		Name:    "Python",
		Rarity:  "RARE",
		Role:    "Attacker",
		BaseHP:  82,
		Moves: []CatalogMoveSpec{
			{
				MoveID:   "python-u1",
				Name:     "Venom Script",
				Slot:     1,
				Damage:   17,
				PP:       3,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypePoisonSequence, Sequence: []int{10, 10, 10}, Duration: 3}},
			},
			{
				MoveID:   "python-u2",
				Name:     "Exponential Runtime",
				Slot:     2,
				Damage:   8,
				PP:       4,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypePoisonSequence, Sequence: []int{9, 18, 36}, Duration: 3, UniqueStatusKey: "python-u2-poison"}},
			},
			{MoveID: "python-u3", Name: "Clean Syntax", Slot: 3, Damage: 18, PP: 10, Accuracy: 98},
			{
				MoveID:   "python-u4",
				Name:     "Indent Restore",
				Slot:     4,
				Damage:   10,
				PP:       10,
				Accuracy: 96,
				Effects:  []BattleMoveEffect{{Type: EffectTypeHealFixed, Amount: 12}},
			},
		},
	},
	{
		TermKey: "cpp",
		Name:    "C++",
		Rarity:  "RARE",
		Role:    "Attacker",
		BaseHP:  86,
		Moves: []CatalogMoveSpec{
			{
				MoveID:   "cpp-u1",
				Name:     "Hello World!",
				Slot:     1,
				Damage:   28,
				PP:       3,
				Accuracy: 75,
				Effects:  []BattleMoveEffect{{Type: EffectTypeBonusIfPrevSlot, RequiredPrevSlot: 2, BonusDamage: 44}},
			},
			{
				MoveID:   "cpp-u2",
				Name:     "Int Main",
				Slot:     2,
				Damage:   7,
				PP:       4,
				Accuracy: 85,
				Effects:  []BattleMoveEffect{{Type: EffectTypeBonusIfPrevSlot, RequiredPrevSlot: 4, BonusDamage: 55}},
			},
			{MoveID: "cpp-u3", Name: "Pointer Strike", Slot: 3, Damage: 18, PP: 10, Accuracy: 98},
			{MoveID: "cpp-u4", Name: "Using Namespace STD", Slot: 4, Damage: 16, PP: 10, Accuracy: 96},
		},
	},
	{
		TermKey: "java",
		Name:    "Java",
		Rarity:  "RARE",
		Role:    "Attacker",
		BaseHP:  86,
		Moves: []CatalogMoveSpec{
			{MoveID: "java-u1", Name: "Bytecode Blast", Slot: 1, Damage: 40, PP: 3, Accuracy: 80},
			{
				MoveID:   "java-u2",
				Name:     "JIT Amplifier",
				Slot:     2,
				Damage:   0,
				PP:       4,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeSetNextDamageMultiplier, Multiplier: 2, MaxMultiplier: 3}},
			},
			{MoveID: "java-u3", Name: "Class Cast", Slot: 3, Damage: 18, PP: 10, Accuracy: 98},
			{
				MoveID:   "java-u4",
				Name:     "Garbage Collection",
				Slot:     4,
				Damage:   10,
				PP:       10,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeHealFixed, Amount: 12}},
			},
		},
	},
	{
		TermKey: "chatgpt",
		Name:    "ChatGPT",
		Rarity:  "LEGENDARY",
		Role:    "Attacker",
		BaseHP:  50,
		Moves: []CatalogMoveSpec{
			{MoveID: "chatgpt-u1", Name: "Prompt Burst", Slot: 1, Damage: 52, PP: 3, Accuracy: 85},
			{MoveID: "chatgpt-u2", Name: "Hallucination Cannon", Slot: 2, Damage: 130, PP: 4, Accuracy: 52},
			{MoveID: "chatgpt-u3", Name: "Token Stream", Slot: 3, Damage: 25, PP: 10, Accuracy: 98},
			{
				MoveID:   "chatgpt-u4",
				Name:     "Context Refresh",
				Slot:     4,
				Damage:   0,
				PP:       10,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeHealFixed, Amount: 32}},
			},
		},
	},
	{
		TermKey: "claude",
		Name:    "Claude",
		Rarity:  "LEGENDARY",
		Role:    "Attacker",
		BaseHP:  84,
		Moves: []CatalogMoveSpec{
			{
				MoveID:   "claude-u1",
				Name:     "Routine Draft",
				Slot:     1,
				Damage:   36,
				PP:       3,
				Accuracy: 80,
				Effects:  []BattleMoveEffect{{Type: EffectTypeGainRoutineStack, Amount: 1, MaxStacks: 3}},
			},
			{
				MoveID:   "claude-u2",
				Name:     "Polished Deliverable",
				Slot:     2,
				Damage:   26,
				PP:       4,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeConsumeRoutineBonus, BonusPerStack: 22, MaxStacks: 3}},
			},
			{MoveID: "claude-u3", Name: "Calm Response", Slot: 3, Damage: 18, PP: 10, Accuracy: 98},
			{
				MoveID:   "claude-u4",
				Name:     "Instant Answer",
				Slot:     4,
				Damage:   16,
				PP:       10,
				Accuracy: 96,
				Effects:  []BattleMoveEffect{{Type: EffectTypeGainRoutineStack, Amount: 1, MaxStacks: 3}},
			},
		},
	},
	{
		TermKey: "docker",
		Name:    "Docker",
		Rarity:  "COMMON",
		Role:    "Defender",
		BaseHP:  94,
		Moves: []CatalogMoveSpec{
			{MoveID: "docker-u1", Name: "Container Slam", Slot: 1, Damage: 30, PP: 3, Accuracy: 90},
			{
				MoveID:   "docker-u2",
				Name:     "Image Rebuild",
				Slot:     2,
				Damage:   18,
				PP:       4,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeHealFixed, Amount: 24}},
			},
			{MoveID: "docker-u3", Name: "Port Punch", Slot: 3, Damage: 15, PP: 10, Accuracy: 96},
			{MoveID: "docker-u4", Name: "Daemon Drive", Slot: 4, Damage: 16, PP: 10, Accuracy: 96},
		},
	},
	{
		TermKey: "git",
		Name:    "Git",
		Rarity:  "RARE",
		Role:    "Defender",
		BaseHP:  96,
		Moves: []CatalogMoveSpec{
			{MoveID: "git-u1", Name: "Commit Cut", Slot: 1, Damage: 20, PP: 3, Accuracy: 90},
			{
				MoveID:   "git-u2",
				Name:     "Hard Reset",
				Slot:     2,
				Damage:   0,
				PP:       4,
				Accuracy: 100,
				Effects: []BattleMoveEffect{
					{Type: EffectTypeRollbackPrevTurnHP},
				},
			},
			{MoveID: "git-u3", Name: "Branch Slice", Slot: 3, Damage: 15, PP: 10, Accuracy: 96},
			{
				MoveID:   "git-u4",
				Name:     "Stash Recover",
				Slot:     4,
				Damage:   8,
				PP:       10,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeHealFixed, Amount: 24}},
			},
		},
	},
	{
		TermKey: "recursion",
		Name:    "Recursion",
		Rarity:  "COMMON",
		Role:    "Defender",
		BaseHP:  108,
		Moves: []CatalogMoveSpec{
			{MoveID: "recursion-u1", Name: "Self-Call", Slot: 1, Damage: 20, PP: 3, Accuracy: 90},
			{
				MoveID:   "recursion-u2",
				Name:     "Base Case Restore",
				Slot:     2,
				Damage:   0,
				PP:       4,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeHealFixed, Amount: 78}},
			},
			{MoveID: "recursion-u3", Name: "Recursive Tap", Slot: 3, Damage: 14, PP: 10, Accuracy: 96},
			{
				MoveID:   "recursion-u4",
				Name:     "Return Value",
				Slot:     4,
				Damage:   10,
				PP:       10,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeHealFixed, Amount: 18}},
			},
		},
	},
	{
		TermKey: "gemini",
		Name:    "Gemini",
		Rarity:  "LEGENDARY",
		Role:    "Defender",
		BaseHP:  148,
		Moves: []CatalogMoveSpec{
			{
				MoveID:   "gemini-u1",
				Name:     "Data From Chrome",
				Slot:     1,
				Damage:   13,
				PP:       3,
				Accuracy: 90,
				Effects:  []BattleMoveEffect{{Type: EffectTypeDrainFromDamage, Multiplier: 4}},
			},
			{
				MoveID:   "gemini-u2",
				Name:     "Model Recovery",
				Slot:     2,
				Damage:   0,
				PP:       4,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeHealFixed, Amount: 60}},
			},
			{MoveID: "gemini-u3", Name: "Inference Pulse", Slot: 3, Damage: 14, PP: 10, Accuracy: 96},
			{
				MoveID:   "gemini-u4",
				Name:     "Output Refinement",
				Slot:     4,
				Damage:   12,
				PP:       10,
				Accuracy: 100,
				Effects:  []BattleMoveEffect{{Type: EffectTypeHealFixed, Amount: 12}},
			},
		},
	},
}

var rosterCatalogByKey map[string]CatalogTermSpec

func init() {
	rosterCatalogByKey = make(map[string]CatalogTermSpec, len(rosterCatalog))
	for _, spec := range rosterCatalog {
		key := NormalizeRosterTermKey(spec.TermKey)
		if key == "" {
			continue
		}
		rosterCatalogByKey[key] = spec
	}
}

func NormalizeRosterTermKey(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return ""
	}
	switch value {
	case "c++", "cpp", "c-plus-plus", "cplusplus":
		return "cpp"
	case "redis":
		return "recursion"
	}

	var out []rune
	prevDash := false
	for _, r := range value {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isAlnum {
			out = append(out, r)
			prevDash = false
			continue
		}
		if r == '-' || r == '_' || r == ' ' {
			if !prevDash {
				out = append(out, '-')
				prevDash = true
			}
		}
	}
	normalized := strings.Trim(string(out), "-")
	if normalized != "" {
		return normalized
	}
	return value
}

func LookupCatalogTerm(termKey string) (CatalogTermSpec, bool) {
	key := NormalizeRosterTermKey(termKey)
	if key == "" {
		return CatalogTermSpec{}, false
	}
	spec, ok := rosterCatalogByKey[key]
	return spec, ok
}

func CatalogTerms() []CatalogTermSpec {
	out := make([]CatalogTermSpec, 0, len(rosterCatalog))
	for _, spec := range rosterCatalog {
		out = append(out, spec)
	}
	return out
}
