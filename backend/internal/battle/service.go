package battle

import (
	"context"
	"fmt"
	"hash/fnv"
	"net/http"
	"strings"
	"sync"
	"time"

	"cs-term-fighter/backend/internal/elo"
	"github.com/google/uuid"
)

const (
	maxEventHistory = 120
	maxDamageBuff   = 8
)

type ActiveBattleStore interface {
	SaveState(ctx context.Context, state *BattleState) error
	LoadState(ctx context.Context, battleID string) (*BattleState, error)
}

type PresenceStore interface {
	EnsureNotInBattle(ctx context.Context, userID string) error
	SetStatus(ctx context.Context, userID string, status string) error
}

type RosterStore interface {
	LoadBattleSide(ctx context.Context, userID string, limit int, selectedTermIDs []string) (BattleSideState, error)
	ListBattleReadyUsers(ctx context.Context, minTerms int, limit int) ([]BattleReadyUser, error)
}

type CompletionStore interface {
	PersistCompletion(ctx context.Context, state *BattleState, reason string) error
}

type WildOutcomeStore interface {
	ApplyWildBattleOutcome(ctx context.Context, outcome WildBattleOutcome) error
}

type TermRestoreStore interface {
	RestoreAllTermsToFullHP(ctx context.Context, userID string) error
}

type WildEncounter struct {
	ID      string
	Species string
	Level   int
}

type WildBattleOutcome struct {
	WinnerPlayerID     string
	ParticipantTermIDs []string
	CaptureTermKey     string
	CaptureTermLevel   int
	BattleXP           int
}

type BattleReadyUser struct {
	UserID    string `json:"userId"`
	Username  string `json:"username"`
	Elo       int    `json:"elo"`
	AvatarURL string `json:"avatarUrl,omitempty"`
	TermCount int    `json:"termCount"`
}

type SnapshotBroadcaster interface {
	BroadcastSnapshot(state *BattleState)
}

type Service struct {
	battleStore      ActiveBattleStore
	presenceStore    PresenceStore
	rosterStore      RosterStore
	completeStore    CompletionStore
	broadcaster      SnapshotBroadcaster
	rosterSize       int
	eloKFactor       int
	mu               sync.Mutex
	wildOutcomeStore WildOutcomeStore
	termRestoreStore TermRestoreStore
}

type ServiceConfig struct {
	BattleStore      ActiveBattleStore
	PresenceStore    PresenceStore
	RosterStore      RosterStore
	CompleteStore    CompletionStore
	Broadcaster      SnapshotBroadcaster
	RosterSize       int
	EloKFactor       int
	WildOutcomeStore WildOutcomeStore
	TermRestoreStore TermRestoreStore
}

func NewService(cfg ServiceConfig) *Service {
	rosterSize := cfg.RosterSize
	if rosterSize <= 0 {
		rosterSize = 3
	}
	eloK := cfg.EloKFactor
	if eloK <= 0 {
		eloK = 32
	}
	return &Service{
		battleStore:      cfg.BattleStore,
		presenceStore:    cfg.PresenceStore,
		rosterStore:      cfg.RosterStore,
		completeStore:    cfg.CompleteStore,
		broadcaster:      cfg.Broadcaster,
		rosterSize:       rosterSize,
		eloKFactor:       eloK,
		wildOutcomeStore: cfg.WildOutcomeStore,
		termRestoreStore: cfg.TermRestoreStore,
	}
}

func (s *Service) CreateBattle(ctx context.Context, playerAID string, playerBID string, playerATermIDs []string, playerBTermIDs []string) (*BattleState, error) {
	if playerAID == "" || playerBID == "" {
		return nil, NewError(http.StatusBadRequest, "playerAId and playerBId are required")
	}
	if playerAID == playerBID {
		return nil, NewError(http.StatusBadRequest, "players must be distinct")
	}

	if err := s.presenceStore.EnsureNotInBattle(ctx, playerAID); err != nil {
		return nil, err
	}
	if err := s.presenceStore.EnsureNotInBattle(ctx, playerBID); err != nil {
		return nil, err
	}

	selectedA, err := normalizeSelectedTermIDs(playerATermIDs)
	if err != nil {
		return nil, err
	}
	selectedB, err := normalizeSelectedTermIDs(playerBTermIDs)
	if err != nil {
		return nil, err
	}

	limitA := s.rosterSize
	if len(selectedA) > 0 {
		limitA = len(selectedA)
	}
	playerA, err := s.rosterStore.LoadBattleSide(ctx, playerAID, limitA, selectedA)
	if err != nil {
		return nil, err
	}
	limitB := s.rosterSize
	if len(selectedB) > 0 {
		limitB = len(selectedB)
	}
	playerB, err := s.rosterStore.LoadBattleSide(ctx, playerBID, limitB, selectedB)
	if err != nil {
		return nil, err
	}

	if len(selectedA) > 0 && len(playerA.Terms) != len(selectedA) {
		return nil, NewError(http.StatusUnprocessableEntity, "playerA term selection is invalid for this roster")
	}
	if len(selectedB) > 0 && len(playerB.Terms) != len(selectedB) {
		return nil, NewError(http.StatusUnprocessableEntity, "playerB term selection is invalid for this roster")
	}
	if len(playerA.Terms) == 0 || len(playerB.Terms) == 0 {
		return nil, NewError(http.StatusUnprocessableEntity, "each player must own at least one usable term")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	state := &BattleState{
		BattleID:     uuid.NewString(),
		Status:       BattleStatusOngoing,
		Turn:         1,
		TurnPlayerID: playerA.PlayerID,
		PlayerA:      playerA,
		PlayerB:      playerB,
		Events:       make([]BattleEvent, 0, 16),
		CreatedAt:    now,
		UpdatedAt:    now,
		Version:      1,
	}
	state.AppendEvent("BATTLE_CREATED", "", fmt.Sprintf("Battle started between %s and %s", playerA.Username, playerB.Username))
	captureTurnStart(&state.PlayerA)
	captureTurnStart(&state.PlayerB)
	startTurn(state, &state.PlayerA)
	markActiveTermAsParticipant(&state.PlayerA)
	markActiveTermAsParticipant(&state.PlayerB)

	if err := s.presenceStore.SetStatus(ctx, playerAID, "IN_BATTLE"); err != nil {
		return nil, err
	}
	if err := s.presenceStore.SetStatus(ctx, playerBID, "IN_BATTLE"); err != nil {
		_ = s.presenceStore.SetStatus(ctx, playerAID, "ONLINE")
		return nil, err
	}

	if err := s.battleStore.SaveState(ctx, state); err != nil {
		_ = s.presenceStore.SetStatus(ctx, playerAID, "ONLINE")
		_ = s.presenceStore.SetStatus(ctx, playerBID, "ONLINE")
		return nil, err
	}

	if s.broadcaster != nil {
		s.broadcaster.BroadcastSnapshot(state)
	}
	return state, nil
}

func (s *Service) GetBattle(ctx context.Context, battleID string) (*BattleState, error) {
	return s.battleStore.LoadState(ctx, battleID)
}

func (s *Service) ListDevBattleUsers(ctx context.Context, limit int) ([]BattleReadyUser, error) {
	if limit <= 0 {
		limit = 32
	}
	return s.rosterStore.ListBattleReadyUsers(ctx, s.rosterSize, limit)
}

func (s *Service) CreateWildBattle(ctx context.Context, playerID string, encounter WildEncounter, selectedTermIDs []string) (*BattleState, error) {
	if strings.TrimSpace(playerID) == "" {
		return nil, NewError(http.StatusBadRequest, "playerId is required")
	}
	if strings.TrimSpace(encounter.ID) == "" {
		return nil, NewError(http.StatusBadRequest, "encounterId is required")
	}
	if encounter.Level < 1 || encounter.Level > 4 {
		return nil, NewError(http.StatusBadRequest, "wild level must be between 1 and 4")
	}
	species := strings.TrimSpace(encounter.Species)
	if species == "" {
		species = "wild-term"
	}

	if err := s.presenceStore.EnsureNotInBattle(ctx, playerID); err != nil {
		return nil, err
	}

	selected, err := normalizeSelectedTermIDs(selectedTermIDs)
	if err != nil {
		return nil, err
	}
	limit := s.rosterSize
	if len(selected) > 0 {
		limit = len(selected)
	}
	playerSide, err := s.rosterStore.LoadBattleSide(ctx, playerID, limit, selected)
	if err != nil {
		return nil, err
	}
	if len(selected) > 0 && len(playerSide.Terms) != len(selected) {
		return nil, NewError(http.StatusUnprocessableEntity, "selected terms are invalid for this roster")
	}
	if len(playerSide.Terms) == 0 {
		return nil, NewError(http.StatusUnprocessableEntity, "player must own at least one usable term")
	}

	level := encounter.Level
	termKey := normalizeTermKey(species)
	wildStats := GenerateTermStatsForTerm(termKey, level)
	wildXP := XPThresholdForLevel(level)

	wildSide := BattleSideState{
		PlayerID:    "wild:" + encounter.ID,
		Username:    "Wild " + species,
		StartingElo: 0,
		CurrentElo:  0,
		Terms: []BattleTermState{
			{
				OwnedTermID: "wild-term:" + encounter.ID,
				Name:        species,
				TermKey:     termKey,
				Rarity:      "WILD",
				Level:       level,
				XP:          wildXP,
				HP:          wildStats.MaxHP,
				MaxHP:       wildStats.MaxHP,
				Power:       wildStats.Power,
				Moves:       ScaleMovesForLevel(termKey, level, defaultWildMoves(species)),
			},
		},
		ActiveTermIndex: 0,
	}

	now := time.Now().UTC().Format(time.RFC3339)
	state := &BattleState{
		BattleID:     uuid.NewString(),
		Status:       BattleStatusOngoing,
		Turn:         1,
		TurnPlayerID: playerSide.PlayerID,
		PlayerA:      playerSide,
		PlayerB:      wildSide,
		Events:       make([]BattleEvent, 0, 16),
		CreatedAt:    now,
		UpdatedAt:    now,
		Version:      1,
	}
	state.AppendEvent("BATTLE_CREATED", "", fmt.Sprintf("Battle started between %s and %s", playerSide.Username, wildSide.Username))
	state.AppendEvent("WILD_ENCOUNTER", playerSide.PlayerID, fmt.Sprintf("Encountered %s", species))
	captureTurnStart(&state.PlayerA)
	captureTurnStart(&state.PlayerB)
	startTurn(state, &state.PlayerA)
	markActiveTermAsParticipant(&state.PlayerA)

	if err := s.presenceStore.SetStatus(ctx, playerID, "IN_BATTLE"); err != nil {
		return nil, err
	}
	if err := s.battleStore.SaveState(ctx, state); err != nil {
		_ = s.presenceStore.SetStatus(ctx, playerID, "ONLINE")
		return nil, err
	}
	if s.broadcaster != nil {
		s.broadcaster.BroadcastSnapshot(state)
	}
	return state, nil
}

func (s *Service) SubmitMove(ctx context.Context, battleID string, playerID string, moveID string) (*BattleState, error) {
	return s.mutateBattleWithWildFollowUp(ctx, battleID, func(ctx context.Context, state *BattleState) error {
		return s.applyMove(ctx, state, playerID, moveID)
	})
}

func (s *Service) SelectActiveTerm(ctx context.Context, battleID string, playerID string, termID string) (*BattleState, error) {
	return s.mutateBattleWithWildFollowUp(ctx, battleID, func(ctx context.Context, state *BattleState) error {
		return s.selectTerm(ctx, state, playerID, termID)
	})
}

func (s *Service) mutateBattleWithWildFollowUp(ctx context.Context, battleID string, fn func(context.Context, *BattleState) error) (*BattleState, error) {
	primary, err := s.mutateBattle(ctx, battleID, fn)
	if err != nil {
		return nil, err
	}

	if shouldResolveWildTurn(primary) {
		if _, err := s.mutateBattle(ctx, battleID, func(ctx context.Context, state *BattleState) error {
			if !shouldResolveWildTurn(state) {
				return nil
			}
			return s.maybeResolveWildTurn(ctx, state)
		}); err != nil {
			return nil, err
		}
	}

	return primary, nil
}

func (s *Service) Forfeit(ctx context.Context, battleID string, playerID string) (*BattleState, error) {
	state, err := s.mutateBattle(ctx, battleID, func(ctx context.Context, state *BattleState) error {
		if state.Status == BattleStatusCompleted {
			_ = s.presenceStore.SetStatus(ctx, playerID, "ONLINE")
			return nil
		}
		_, defender, err := state.SideForPlayer(playerID)
		if err != nil {
			return NewError(http.StatusForbidden, "player is not in this battle")
		}
		return s.completeBattle(ctx, state, defender.PlayerID, playerID, "FORFEIT")
	})
	if err != nil {
		return nil, err
	}

	if s.termRestoreStore != nil && !isWildPlayerID(playerID) {
		if err := s.termRestoreStore.RestoreAllTermsToFullHP(ctx, playerID); err != nil {
			return nil, err
		}
	}
	return state, nil
}

func (s *Service) mutateBattle(ctx context.Context, battleID string, fn func(context.Context, *BattleState) error) (*BattleState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	state, err := s.battleStore.LoadState(ctx, battleID)
	if err != nil {
		return nil, err
	}
	if err := fn(ctx, state); err != nil {
		return nil, err
	}

	state.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	state.Version++
	if len(state.Events) > maxEventHistory {
		state.Events = state.Events[len(state.Events)-maxEventHistory:]
	}

	if err := s.battleStore.SaveState(ctx, state); err != nil {
		return nil, err
	}
	if s.broadcaster != nil {
		s.broadcaster.BroadcastSnapshot(state)
	}
	return state, nil
}

func (s *Service) applyMove(ctx context.Context, state *BattleState, actorID string, moveID string) error {
	return s.executeMoveAction(ctx, state, actorID, moveID)
}

func (s *Service) executeMoveAction(ctx context.Context, state *BattleState, actorID string, moveID string) error {
	if state.Status != BattleStatusOngoing {
		return NewError(http.StatusConflict, "battle is not ongoing")
	}
	if state.PendingSwitchFor != nil {
		return NewError(http.StatusConflict, "active switch is required before next move")
	}
	if state.TurnPlayerID != actorID {
		return NewError(http.StatusForbidden, "it is not this player's turn")
	}
	if moveID == "" {
		return NewError(http.StatusBadRequest, "moveId is required")
	}

	attackerSide, defenderSide, err := state.SideForPlayer(actorID)
	if err != nil {
		return NewError(http.StatusForbidden, "player is not in this battle")
	}
	if attackerSide.PlayerID == defenderSide.PlayerID {
		return NewError(http.StatusUnprocessableEntity, "battle state has invalid side mapping")
	}
	attacker := attackerSide.ActiveTerm()
	defender := defenderSide.ActiveTerm()
	if attacker == nil || defender == nil {
		return NewError(http.StatusUnprocessableEntity, "battle state has invalid active term")
	}
	if attacker.Fainted || attacker.HP <= 0 {
		return NewError(http.StatusConflict, "active term has fainted")
	}

	moveIndex := -1
	for i := range attacker.Moves {
		if attacker.Moves[i].MoveID == moveID {
			moveIndex = i
			break
		}
	}
	if moveIndex == -1 {
		return NewError(http.StatusBadRequest, "move is not available for active term")
	}
	if attacker.Moves[moveIndex].Remaining <= 0 {
		return NewError(http.StatusConflict, "move has no remaining uses")
	}

	move := attacker.Moves[moveIndex]
	attacker.Moves[moveIndex].Remaining--

	state.AppendEvent("MOVE_USED", actorID, fmt.Sprintf("%s used %s", attacker.Name, move.Name))
	slot := move.Slot
	if slot <= 0 {
		slot = moveIndex + 1
	}

	if !MoveHits(state.BattleID, state.Turn, actorID, move.MoveID, move.Accuracy) {
		attacker.Volatile.LastMoveHit = false
		attacker.Volatile.LastSuccessfulMoveSlot = 0
		state.AppendEvent("MOVE_MISSED", actorID, fmt.Sprintf("%s missed!", move.Name))
		if attacker.Volatile.NextDamageMultiplier > 1 {
			state.AppendEvent("EFFECT_APPLIED", actorID, fmt.Sprintf("%s's damage buff remains active", attacker.Name))
		}
		return s.finishTurnAfterAction(ctx, state, attackerSide, defenderSide, false)
	}

	damage := CalculateDamage(attacker, defender, move)
	damage = applyPreDamageModifiers(state, attacker, move, damage)
	damage = max(0, damage)

	if damage > 0 {
		applied := min(defender.HP, damage)
		defender.HP -= applied
		if defender.HP < 0 {
			defender.HP = 0
		}
		state.AppendEvent("DAMAGE_APPLIED", actorID, fmt.Sprintf("%s took %d damage", defender.Name, applied))
		damage = applied
	} else {
		damage = 0
	}

	applyMoveHitEffects(state, attackerSide, defenderSide, move, damage)
	attacker.Volatile.LastMoveHit = true
	attacker.Volatile.LastSuccessfulMoveSlot = slot

	return s.finishTurnAfterAction(ctx, state, attackerSide, defenderSide, true)
}

func (s *Service) selectTerm(ctx context.Context, state *BattleState, playerID string, termID string) error {
	if state.Status != BattleStatusOngoing {
		return NewError(http.StatusConflict, "battle is not ongoing")
	}
	if termID == "" {
		return NewError(http.StatusBadRequest, "termId is required")
	}

	forcedSwitch := state.PendingSwitchFor != nil && *state.PendingSwitchFor == playerID
	if state.PendingSwitchFor != nil && !forcedSwitch {
		return NewError(http.StatusConflict, "active switch is required before next move")
	}
	if !forcedSwitch && state.TurnPlayerID != playerID {
		return NewError(http.StatusForbidden, "it is not this player's turn")
	}

	side, defender, err := state.SideForPlayer(playerID)
	if err != nil {
		return NewError(http.StatusForbidden, "player is not in this battle")
	}

	target := -1
	for i := range side.Terms {
		if side.Terms[i].OwnedTermID == termID {
			target = i
			break
		}
	}
	if target == -1 {
		return NewError(http.StatusBadRequest, "term does not belong to player")
	}
	if side.Terms[target].Fainted || side.Terms[target].HP <= 0 {
		return NewError(http.StatusBadRequest, "cannot switch to a fainted term")
	}
	if target == side.ActiveTermIndex {
		return NewError(http.StatusBadRequest, "selected term is already active")
	}

	side.ActiveTermIndex = target
	side.MarkParticipatedTerm(side.Terms[target].OwnedTermID)
	captureTurnStart(side)
	state.AppendEvent("TERM_SWITCHED", playerID, fmt.Sprintf("%s switched to %s", side.Username, side.Terms[target].Name))
	if forcedSwitch {
		state.PendingSwitchFor = nil
	}
	state.Turn++
	startTurn(state, defender)
	return nil
}

func (s *Service) completeBattle(ctx context.Context, state *BattleState, winnerID string, loserID string, reason string) error {
	if state.Status == BattleStatusCompleted {
		return NewError(http.StatusConflict, "battle already completed")
	}

	state.Status = BattleStatusCompleted
	state.WinnerPlayerID = &winnerID
	state.PendingSwitchFor = nil
	defer func() {
		if !isWildPlayerID(winnerID) {
			_ = s.presenceStore.SetStatus(ctx, winnerID, "ONLINE")
		}
		if !isWildPlayerID(loserID) {
			_ = s.presenceStore.SetStatus(ctx, loserID, "ONLINE")
		}
	}()

	isPVP := !isWildPlayerID(state.PlayerA.PlayerID) && !isWildPlayerID(state.PlayerB.PlayerID)
	if isPVP {
		scoreA := 0.0
		if winnerID == state.PlayerA.PlayerID {
			scoreA = 1.0
		}
		newA, newB := elo.Apply(state.PlayerA.StartingElo, state.PlayerB.StartingElo, scoreA, s.eloKFactor)
		state.PlayerA.CurrentElo = newA
		state.PlayerB.CurrentElo = newB

		if err := s.completeStore.PersistCompletion(ctx, state, reason); err != nil {
			return err
		}
	}

	if !isPVP && !isWildPlayerID(winnerID) && isWildPlayerID(loserID) {
		playerSide, wildSide := state.resolvePlayerAndWildSides()
		playerTerm := playerSide.ActiveTerm()
		wildTerm := wildSide.ActiveTerm()
		if playerTerm != nil && wildTerm != nil {
			rewardXP := computeWildBattleRewardXP(state.BattleID, playerTerm.Level, wildTerm.Level)
			applyWildBattleXPToSide(playerSide, rewardXP)

			captureKey := normalizeTermKey(wildTerm.TermKey)
			if captureKey == "" {
				captureKey = normalizeTermKey(wildTerm.Name)
			}
			participants := playerSide.ParticipatingTerms()
			state.AppendEvent("WILD_XP_GAINED", winnerID, fmt.Sprintf("Wild victory rewards %d XP to participating terms", rewardXP))

			if s.wildOutcomeStore != nil {
				if err := s.wildOutcomeStore.ApplyWildBattleOutcome(ctx, WildBattleOutcome{
					WinnerPlayerID:     winnerID,
					ParticipantTermIDs: participants,
					CaptureTermKey:     captureKey,
					CaptureTermLevel:   wildTerm.Level,
					BattleXP:           rewardXP,
				}); err != nil {
					return err
				}
			}
		}
	}

	state.AppendEvent("BATTLE_COMPLETED", winnerID, fmt.Sprintf("Battle complete. Winner: %s", winnerID))
	return nil
}

func (s *Service) maybeResolveWildTurn(ctx context.Context, state *BattleState) error {
	if state.Status != BattleStatusOngoing || state.PendingSwitchFor != nil {
		return nil
	}
	if !isWildPlayerID(state.TurnPlayerID) {
		return nil
	}

	attackerSide, defenderSide, err := state.SideForPlayer(state.TurnPlayerID)
	if err != nil {
		return err
	}
	attacker := attackerSide.ActiveTerm()
	defender := defenderSide.ActiveTerm()
	if attacker == nil || defender == nil || len(attacker.Moves) == 0 {
		return nil
	}
	if !hasUsableMoves(attacker) {
		state.AppendEvent("NO_MOVES_LEFT", attackerSide.PlayerID, fmt.Sprintf("%s has no moves left", attacker.Name))
		return s.finishTurnAfterAction(ctx, state, attackerSide, defenderSide, false)
	}
	moveID := pickWildMove(attacker, state.BattleID, state.Turn)
	if moveID == "" {
		state.AppendEvent("NO_MOVES_LEFT", attackerSide.PlayerID, fmt.Sprintf("%s has no moves left", attacker.Name))
		return s.finishTurnAfterAction(ctx, state, attackerSide, defenderSide, false)
	}
	return s.executeMoveAction(ctx, state, attackerSide.PlayerID, moveID)
}

func pickWildMove(attacker *BattleTermState, battleID string, turn int) string {
	if attacker == nil || len(attacker.Moves) == 0 {
		return ""
	}

	type candidate struct {
		index  int
		weight int
	}
	candidates := make([]candidate, 0, len(attacker.Moves))
	totalWeight := 0
	for i, move := range attacker.Moves {
		if move.Remaining <= 0 {
			continue
		}
		slot := move.Slot
		if slot <= 0 {
			slot = i + 1
		}
		weight := 10
		if slot == 1 || slot == 2 {
			weight = 40
		}
		candidates = append(candidates, candidate{index: i, weight: weight})
		totalWeight += weight
	}
	if len(candidates) == 0 {
		return ""
	}

	roll := deterministicRange(fmt.Sprintf("%s:%d:%s:wild-move", battleID, turn, attacker.OwnedTermID), 1, totalWeight)
	running := 0
	for _, candidate := range candidates {
		running += candidate.weight
		if roll <= running {
			return attacker.Moves[candidate.index].MoveID
		}
	}
	return attacker.Moves[candidates[len(candidates)-1].index].MoveID
}

func hasUsableMoves(attacker *BattleTermState) bool {
	if attacker == nil {
		return false
	}
	for _, move := range attacker.Moves {
		if move.Remaining > 0 {
			return true
		}
	}
	return false
}

func applyPreDamageModifiers(state *BattleState, attacker *BattleTermState, move BattleMove, damage int) int {
	if attacker == nil {
		return max(0, damage)
	}
	if damage > 0 && attacker.Volatile.NextDamageMultiplier > 1 {
		damage *= attacker.Volatile.NextDamageMultiplier
		state.AppendEvent("EFFECT_APPLIED", "", fmt.Sprintf("%s gained x%d damage", attacker.Name, attacker.Volatile.NextDamageMultiplier))
		attacker.Volatile.NextDamageMultiplier = 1
	}

	for _, effect := range move.Effects {
		switch effect.Type {
		case EffectTypeBonusIfPrevSlot:
			if attacker.Volatile.LastMoveHit && attacker.Volatile.LastSuccessfulMoveSlot == effect.RequiredPrevSlot {
				damage += effect.BonusDamage
				state.AppendEvent("EFFECT_APPLIED", "", fmt.Sprintf("%s combo bonus +%d damage", attacker.Name, effect.BonusDamage))
			}
		case EffectTypeConsumeRoutineBonus:
			stacks := attacker.Volatile.RoutineStacks
			if effect.MaxStacks > 0 && stacks > effect.MaxStacks {
				stacks = effect.MaxStacks
			}
			if stacks > 0 {
				bonus := stacks * effect.BonusPerStack
				damage += bonus
				attacker.Volatile.RoutineStacks = max(0, attacker.Volatile.RoutineStacks-stacks)
				state.AppendEvent("EFFECT_APPLIED", "", fmt.Sprintf("%s consumed %d stack(s) for +%d damage", attacker.Name, stacks, bonus))
			}
		}
	}
	return max(0, damage)
}

func applyMoveHitEffects(state *BattleState, attackerSide *BattleSideState, defenderSide *BattleSideState, move BattleMove, damageDealt int) {
	if attackerSide == nil || defenderSide == nil {
		return
	}
	attacker := attackerSide.ActiveTerm()
	defender := defenderSide.ActiveTerm()
	if attacker == nil || defender == nil {
		return
	}

	for _, effect := range move.Effects {
		switch effect.Type {
		case EffectTypeHealFixed:
			if healed := healTerm(attacker, effect.Amount); healed > 0 {
				state.AppendEvent("HEAL_APPLIED", attackerSide.PlayerID, fmt.Sprintf("%s healed %d HP", attacker.Name, healed))
			}
		case EffectTypePoisonSequence:
			sequence := effect.Sequence
			if len(sequence) == 0 || effect.Duration <= 0 {
				continue
			}
			if len(sequence) > effect.Duration {
				sequence = sequence[:effect.Duration]
			}
			copied := make([]int, 0, len(sequence))
			for _, v := range sequence {
				if v > 0 {
					copied = append(copied, v)
				}
			}
			if len(copied) == 0 {
				continue
			}
			sourceKey := strings.TrimSpace(effect.UniqueStatusKey)
			if sourceKey != "" && hasActivePoisonWithSource(defender.Volatile.Poisons, sourceKey) {
				state.AppendEvent("EFFECT_APPLIED", attackerSide.PlayerID, fmt.Sprintf("%s is already affected by %s", defender.Name, move.Name))
				continue
			}
			defender.Volatile.Poisons = append(defender.Volatile.Poisons, BattlePoisonState{
				Sequence:  copied,
				Index:     0,
				SourceKey: sourceKey,
			})
			state.AppendEvent("EFFECT_APPLIED", attackerSide.PlayerID, fmt.Sprintf("%s was poisoned (stacks: %d)", defender.Name, len(defender.Volatile.Poisons)))
		case EffectTypeGainRoutineStack:
			gain := effect.Amount
			if gain <= 0 {
				gain = 1
			}
			maxStacks := effect.MaxStacks
			if maxStacks <= 0 {
				maxStacks = 3
			}
			attacker.Volatile.RoutineStacks = min(maxStacks, attacker.Volatile.RoutineStacks+gain)
			state.AppendEvent("EFFECT_APPLIED", attackerSide.PlayerID, fmt.Sprintf("%s gained a routine stack (%d)", attacker.Name, attacker.Volatile.RoutineStacks))
		case EffectTypeSetNextDamageMultiplier:
			multiplier := effect.Multiplier
			if multiplier > 1 {
				current := attacker.Volatile.NextDamageMultiplier
				if current < 1 {
					current = 1
				}
				increment := multiplier - 1
				next := current + increment
				cap := effect.MaxMultiplier
				if cap < 2 {
					cap = maxDamageBuff
				}
				if next > cap {
					next = cap
				}
				attacker.Volatile.NextDamageMultiplier = next
				if next > current {
					state.AppendEvent("EFFECT_APPLIED", attackerSide.PlayerID, fmt.Sprintf("%s prepared a x%d damage buff", attacker.Name, next))
				} else {
					state.AppendEvent("EFFECT_APPLIED", attackerSide.PlayerID, fmt.Sprintf("%s damage buff is capped at x%d", attacker.Name, cap))
				}
			}
		case EffectTypeRollbackPrevTurnHP:
			targetHP := attacker.Volatile.PreviousTurnStartHP
			if targetHP <= 0 {
				// If this is the first move cycle, rollback has no source snapshot.
				continue
			}
			targetHP = min(targetHP, attacker.MaxHP)
			if targetHP > attacker.HP {
				restored := targetHP - attacker.HP
				attacker.HP = targetHP
				state.AppendEvent("HEAL_APPLIED", attackerSide.PlayerID, fmt.Sprintf("%s rolled back %d HP", attacker.Name, restored))

				rebound := restored / 2
				if rebound > 0 && defender.HP > 0 {
					applied := min(defender.HP, rebound)
					defender.HP -= applied
					if defender.HP < 0 {
						defender.HP = 0
					}
					state.AppendEvent("DAMAGE_APPLIED", attackerSide.PlayerID, fmt.Sprintf("%s took %d rebound damage", defender.Name, applied))
				}
			}
		case EffectTypeDrainFromDamage:
			if effect.Multiplier > 0 && damageDealt > 0 {
				if healed := healTerm(attacker, damageDealt*effect.Multiplier); healed > 0 {
					state.AppendEvent("HEAL_APPLIED", attackerSide.PlayerID, fmt.Sprintf("%s drained %d HP", attacker.Name, healed))
				}
			}
		}
	}
}

func healTerm(term *BattleTermState, amount int) int {
	if term == nil || amount <= 0 || term.HP <= 0 {
		return 0
	}
	before := term.HP
	term.HP += amount
	if term.HP > term.MaxHP {
		term.HP = term.MaxHP
	}
	return term.HP - before
}

func captureTurnStart(side *BattleSideState) {
	if side == nil {
		return
	}
	active := side.ActiveTerm()
	if active == nil {
		return
	}
	if active.Volatile.CurrentTurnStartHP > 0 {
		active.Volatile.PreviousTurnStartHP = active.Volatile.CurrentTurnStartHP
	}
	active.Volatile.CurrentTurnStartHP = active.HP
}

func startTurn(state *BattleState, side *BattleSideState) {
	if state == nil || side == nil {
		return
	}
	state.TurnPlayerID = side.PlayerID
	captureTurnStart(side)
	state.AppendEvent("TURN_STARTED", state.TurnPlayerID, fmt.Sprintf("%s's turn", side.Username))
}

func applyEndOfTurnStatuses(state *BattleState, side *BattleSideState) {
	if side == nil {
		return
	}
	active := side.ActiveTerm()
	if active == nil || active.HP <= 0 || len(active.Volatile.Poisons) == 0 {
		return
	}

	totalDamage := 0
	tickedStacks := 0
	beforeStacks := len(active.Volatile.Poisons)
	remaining := make([]BattlePoisonState, 0, len(active.Volatile.Poisons))
	for _, poison := range active.Volatile.Poisons {
		if poison.Index < 0 || poison.Index >= len(poison.Sequence) {
			continue
		}
		tick := poison.Sequence[poison.Index]
		poison.Index++
		if tick > 0 && active.HP > 0 {
			applied := min(active.HP, tick)
			active.HP -= applied
			totalDamage += applied
			tickedStacks++
		}
		if poison.Index < len(poison.Sequence) {
			remaining = append(remaining, poison)
		}
	}
	active.Volatile.Poisons = remaining
	if totalDamage > 0 {
		state.AppendEvent("STATUS_TICK", side.PlayerID, fmt.Sprintf("%s took %d poison damage from %d stack(s)", active.Name, totalDamage, tickedStacks))
	}
	if beforeStacks > 0 && len(remaining) == 0 {
		state.AppendEvent("EFFECT_APPLIED", side.PlayerID, fmt.Sprintf("%s is no longer poisoned", active.Name))
	}
}

func hasActivePoisonWithSource(poisons []BattlePoisonState, sourceKey string) bool {
	sourceKey = strings.TrimSpace(sourceKey)
	if sourceKey == "" {
		return false
	}
	for _, poison := range poisons {
		if strings.TrimSpace(poison.SourceKey) == sourceKey {
			return true
		}
	}
	return false
}

func (s *Service) finishTurnAfterAction(ctx context.Context, state *BattleState, attackerSide *BattleSideState, defenderSide *BattleSideState, _ bool) error {
	if state.Status != BattleStatusOngoing || attackerSide == nil || defenderSide == nil {
		return nil
	}

	applyEndOfTurnStatuses(state, attackerSide)

	attacker := attackerSide.ActiveTerm()
	defender := defenderSide.ActiveTerm()
	attackerFainted := attacker != nil && attacker.HP <= 0
	defenderFainted := defender != nil && defender.HP <= 0

	if defenderFainted && !defender.Fainted {
		defender.Fainted = true
		state.AppendEvent("TERM_FAINTED", defenderSide.PlayerID, fmt.Sprintf("%s fainted", defender.Name))
	}
	if attackerFainted && !attacker.Fainted {
		attacker.Fainted = true
		state.AppendEvent("TERM_FAINTED", attackerSide.PlayerID, fmt.Sprintf("%s fainted", attacker.Name))
	}

	if defenderFainted && !defenderSide.HasAvailableTerms() {
		return s.completeBattle(ctx, state, attackerSide.PlayerID, defenderSide.PlayerID, "KO")
	}
	if attackerFainted && !attackerSide.HasAvailableTerms() {
		return s.completeBattle(ctx, state, defenderSide.PlayerID, attackerSide.PlayerID, "KO")
	}

	if defenderFainted {
		state.Turn++
		state.TurnPlayerID = defenderSide.PlayerID
		pending := defenderSide.PlayerID
		state.PendingSwitchFor = &pending
		state.AppendEvent("SWITCH_REQUIRED", defenderSide.PlayerID, fmt.Sprintf("%s must switch terms", defenderSide.Username))
		return nil
	}

	if attackerFainted {
		state.Turn++
		state.TurnPlayerID = attackerSide.PlayerID
		pending := attackerSide.PlayerID
		state.PendingSwitchFor = &pending
		state.AppendEvent("SWITCH_REQUIRED", attackerSide.PlayerID, fmt.Sprintf("%s must switch terms", attackerSide.Username))
		return nil
	}

	state.Turn++
	startTurn(state, defenderSide)
	return nil
}

func (state *BattleState) resolvePlayerAndWildSides() (*BattleSideState, *BattleSideState) {
	if isWildPlayerID(state.PlayerA.PlayerID) {
		return &state.PlayerB, &state.PlayerA
	}
	return &state.PlayerA, &state.PlayerB
}

func markActiveTermAsParticipant(side *BattleSideState) {
	if side == nil {
		return
	}
	active := side.ActiveTerm()
	if active == nil {
		return
	}
	side.MarkParticipatedTerm(active.OwnedTermID)
}

func defaultWildMoves(species string) []BattleMove {
	species = strings.TrimSpace(species)
	if species == "" {
		species = "Wild"
	}
	return []BattleMove{
		{MoveID: "wild-u1", Name: species + " Util 1", Slot: 1, Power: 30, Accuracy: 90, Remaining: defaultPPForSlot(1)},
		{MoveID: "wild-u2", Name: species + " Util 2", Slot: 2, Power: 24, Accuracy: 95, Remaining: defaultPPForSlot(2)},
		{MoveID: "wild-u3", Name: species + " Util 3", Slot: 3, Power: 20, Accuracy: 96, Remaining: defaultPPForSlot(3)},
		{MoveID: "wild-u4", Name: species + " Util 4", Slot: 4, Power: 16, Accuracy: 98, Remaining: defaultPPForSlot(4)},
	}
}

func computeWildBattleRewardXP(battleID string, winningTermLevel int, wildLevel int) int {
	winningTermLevel = ClampLevel(winningTermLevel)
	wildLevel = ClampLevel(wildLevel)
	if wildLevel > 4 {
		wildLevel = 4
	}
	multiplier := deterministicRange(fmt.Sprintf("%s:%d:%d:wild-reward-multiplier", battleID, winningTermLevel, wildLevel), 2, 4)
	return (winningTermLevel + wildLevel) * multiplier
}

func deterministicRange(seed string, minValue int, maxValue int) int {
	if minValue > maxValue {
		minValue, maxValue = maxValue, minValue
	}
	if minValue == maxValue {
		return minValue
	}
	span := maxValue - minValue + 1
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	return minValue + int(h.Sum32()%uint32(span))
}

func applyWildBattleXPToSide(side *BattleSideState, rewardXP int) {
	if side == nil || rewardXP <= 0 {
		return
	}
	participants := side.ParticipatingTerms()
	if len(participants) == 0 {
		return
	}
	participantSet := make(map[string]struct{}, len(participants))
	for _, termID := range participants {
		if strings.TrimSpace(termID) == "" {
			continue
		}
		participantSet[termID] = struct{}{}
	}
	if len(participantSet) == 0 {
		return
	}

	for i := range side.Terms {
		term := &side.Terms[i]
		if _, ok := participantSet[term.OwnedTermID]; !ok {
			continue
		}
		nextXP, nextLevel := ApplyXPGain(term.XP, rewardXP)
		term.XP = nextXP
		if nextLevel != term.Level {
			stats := GenerateTermStatsForTerm(term.TermKey, nextLevel)
			term.Level = nextLevel
			term.MaxHP = stats.MaxHP
			term.HP = stats.MaxHP
			term.Power = stats.Power
		}
		term.Moves = ScaleMovesForLevel(term.TermKey, term.Level, term.Moves)
	}
}

func isWildPlayerID(playerID string) bool {
	return strings.HasPrefix(playerID, "wild:")
}

func shouldResolveWildTurn(state *BattleState) bool {
	return state.Status == BattleStatusOngoing && state.PendingSwitchFor == nil && isWildPlayerID(state.TurnPlayerID)
}

func normalizeTermKey(value string) string {
	return NormalizeRosterTermKey(value)
}

func normalizeSelectedTermIDs(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, termID := range raw {
		termID = strings.TrimSpace(termID)
		if termID == "" {
			continue
		}
		if _, ok := seen[termID]; ok {
			continue
		}
		seen[termID] = struct{}{}
		out = append(out, termID)
	}
	if len(out) == 0 {
		return nil, NewError(http.StatusBadRequest, "selectedTermIds must include at least one term id")
	}
	if len(out) > 3 {
		return nil, NewError(http.StatusBadRequest, "selectedTermIds cannot contain more than 3 term ids")
	}
	return out, nil
}
