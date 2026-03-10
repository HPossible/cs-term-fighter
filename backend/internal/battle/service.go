package battle

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"cs-term-fighter/backend/internal/elo"
	"github.com/google/uuid"
)

const (
	maxEventHistory = 120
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
	battleStore   ActiveBattleStore
	presenceStore PresenceStore
	rosterStore   RosterStore
	completeStore CompletionStore
	broadcaster   SnapshotBroadcaster
	rosterSize    int
	eloKFactor    int
	mu            sync.Mutex
	wildOutcomeStore WildOutcomeStore
}

type ServiceConfig struct {
	BattleStore   ActiveBattleStore
	PresenceStore PresenceStore
	RosterStore   RosterStore
	CompleteStore CompletionStore
	Broadcaster   SnapshotBroadcaster
	RosterSize    int
	EloKFactor    int
	WildOutcomeStore WildOutcomeStore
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
		battleStore:   cfg.BattleStore,
		presenceStore: cfg.PresenceStore,
		rosterStore:   cfg.RosterStore,
		completeStore: cfg.CompleteStore,
		broadcaster:   cfg.Broadcaster,
		rosterSize:    rosterSize,
		eloKFactor:    eloK,
		wildOutcomeStore: cfg.WildOutcomeStore,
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
	state.AppendEvent("TURN_STARTED", state.TurnPlayerID, fmt.Sprintf("%s's turn", playerA.Username))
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
	wildTermSeed := "wild-term:" + encounter.ID
	wildStats := GenerateTermStats(wildTermSeed, level)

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
				XP:          0,
				HP:          wildStats.MaxHP,
				MaxHP:       wildStats.MaxHP,
				Power:       wildStats.Power,
				Moves:       ScaleMovesForLevel(wildTermSeed, level, defaultWildMoves(species)),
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
	state.AppendEvent("TURN_STARTED", state.TurnPlayerID, fmt.Sprintf("%s's turn", playerSide.Username))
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
	return s.mutateBattle(ctx, battleID, func(ctx context.Context, state *BattleState) error {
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
	if !MoveHits(state.BattleID, state.Turn, actorID, move.MoveID, move.Accuracy) {
		state.AppendEvent("MOVE_MISSED", actorID, fmt.Sprintf("%s missed!", move.Name))
		state.Turn++
		state.TurnPlayerID = defenderSide.PlayerID
		state.AppendEvent("TURN_STARTED", state.TurnPlayerID, fmt.Sprintf("%s's turn", defenderSide.Username))
		return nil
	}

	damage := CalculateDamage(attacker, defender, move)
	defender.HP -= damage
	if defender.HP < 0 {
		defender.HP = 0
	}
	state.AppendEvent("DAMAGE_APPLIED", actorID, fmt.Sprintf("%s took %d damage", defender.Name, damage))

	if defender.HP == 0 {
		defender.Fainted = true
		state.AppendEvent("TERM_FAINTED", defenderSide.PlayerID, fmt.Sprintf("%s fainted", defender.Name))

		if !defenderSide.HasAvailableTerms() {
			return s.completeBattle(ctx, state, attackerSide.PlayerID, defenderSide.PlayerID, "KO")
		}

		state.Turn++
		state.TurnPlayerID = defenderSide.PlayerID
		pending := defenderSide.PlayerID
		state.PendingSwitchFor = &pending
		state.AppendEvent("SWITCH_REQUIRED", defenderSide.PlayerID, fmt.Sprintf("%s must switch terms", defenderSide.Username))
		return nil
	}

	state.Turn++
	state.TurnPlayerID = defenderSide.PlayerID
	state.AppendEvent("TURN_STARTED", state.TurnPlayerID, fmt.Sprintf("%s's turn", defenderSide.Username))
	return nil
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
	state.AppendEvent("TERM_SWITCHED", playerID, fmt.Sprintf("%s switched to %s", side.Username, side.Terms[target].Name))
	if forcedSwitch {
		state.PendingSwitchFor = nil
	}
	state.Turn++
	state.TurnPlayerID = defender.PlayerID
	state.AppendEvent("TURN_STARTED", state.TurnPlayerID, fmt.Sprintf("%s's turn", defender.Username))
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

	moveIndex := 0
	for i := range attacker.Moves {
		if attacker.Moves[i].Remaining > 0 {
			moveIndex = i
			break
		}
	}
	move := attacker.Moves[moveIndex]
	if attacker.Moves[moveIndex].Remaining > 0 {
		attacker.Moves[moveIndex].Remaining--
	}

	state.AppendEvent("MOVE_USED", attackerSide.PlayerID, fmt.Sprintf("%s used %s", attacker.Name, move.Name))
	if !MoveHits(state.BattleID, state.Turn, attackerSide.PlayerID, move.MoveID, move.Accuracy) {
		state.AppendEvent("MOVE_MISSED", attackerSide.PlayerID, fmt.Sprintf("%s missed!", move.Name))
		state.Turn++
		state.TurnPlayerID = defenderSide.PlayerID
		state.AppendEvent("TURN_STARTED", state.TurnPlayerID, fmt.Sprintf("%s's turn", defenderSide.Username))
		return nil
	}

	damage := CalculateDamage(attacker, defender, move)
	defender.HP -= damage
	if defender.HP < 0 {
		defender.HP = 0
	}
	state.AppendEvent("DAMAGE_APPLIED", attackerSide.PlayerID, fmt.Sprintf("%s took %d damage", defender.Name, damage))

	if defender.HP == 0 {
		defender.Fainted = true
		state.AppendEvent("TERM_FAINTED", defenderSide.PlayerID, fmt.Sprintf("%s fainted", defender.Name))
		if !defenderSide.HasAvailableTerms() {
			return s.completeBattle(ctx, state, attackerSide.PlayerID, defenderSide.PlayerID, "KO")
		}

		state.Turn++
		state.TurnPlayerID = defenderSide.PlayerID
		pending := defenderSide.PlayerID
		state.PendingSwitchFor = &pending
		state.AppendEvent("SWITCH_REQUIRED", defenderSide.PlayerID, fmt.Sprintf("%s must switch terms", defenderSide.Username))
		return nil
	}

	state.Turn++
	state.TurnPlayerID = defenderSide.PlayerID
	state.AppendEvent("TURN_STARTED", state.TurnPlayerID, fmt.Sprintf("%s's turn", defenderSide.Username))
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
		{MoveID: "wild-strike", Name: species + " Strike"},
		{MoveID: "wild-rush", Name: species + " Rush"},
	}
}

func computeWildBattleRewardXP(battleID string, playerLevel int, wildLevel int) int {
	playerLevel = ClampLevel(playerLevel)
	wildLevel = ClampLevel(wildLevel)
	if wildLevel > 4 {
		wildLevel = 4
	}
	multiplier := seededRange(fmt.Sprintf("%s:%d:%d:wild-reward-multiplier", battleID, playerLevel, wildLevel), 2, 4)
	return (playerLevel + wildLevel) * multiplier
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
			stats := GenerateTermStats(term.OwnedTermID, nextLevel)
			term.Level = nextLevel
			term.MaxHP = stats.MaxHP
			term.HP = stats.MaxHP
			term.Power = stats.Power
		}
		term.Moves = ScaleMovesForLevel(term.OwnedTermID, term.Level, term.Moves)
	}
}

func isWildPlayerID(playerID string) bool {
	return strings.HasPrefix(playerID, "wild:")
}

func shouldResolveWildTurn(state *BattleState) bool {
	return state.Status == BattleStatusOngoing && state.PendingSwitchFor == nil && isWildPlayerID(state.TurnPlayerID)
}

func normalizeTermKey(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return ""
	}
	switch value {
	case "c++", "cpp", "c-plus-plus", "cplusplus":
		return "cpp"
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
	return strings.Trim(string(out), "-")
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
