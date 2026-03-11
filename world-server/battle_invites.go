package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

const (
	defaultBattleAPIBaseURL = "http://localhost:3001"
	battleInviteTTL         = 20 * time.Second
	battleCreateTimeout     = 5 * time.Second
	battleInviteMaxDistance = 2.0
)

var (
	battleInviteSeq atomic.Uint64
	uuidLikePattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

type battleInviteStatus string

const (
	battleInvitePending  battleInviteStatus = "pending"
	battleInviteAccepted battleInviteStatus = "accepted"
	battleInviteRejected battleInviteStatus = "rejected"
	battleInviteExpired  battleInviteStatus = "expired"
)

type battleInvite struct {
	ID           string
	FromPlayerID string
	ToPlayerID   string
	FromTermIDs  []string
	ToTermIDs    []string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	Status       battleInviteStatus
}

type battleInviteRequestCommand struct {
	client         *wsClient
	targetPlayerID string
	selectedTermIDs []string
}

type battleInviteResponseCommand struct {
	client          *wsClient
	inviteID        string
	accept          bool
	selectedTermIDs []string
}

type battleInviteCreatedCommand struct {
	inviteID string
	battleID string
	err      error
}

type battleCreator interface {
	CreateBattle(ctx context.Context, playerAID string, playerBID string, playerATermIDs []string, playerBTermIDs []string) (string, error)
}

type httpBattleCreator struct {
	baseURL string
	client  *http.Client
}

func newHTTPBattleCreator(baseURL string) battleCreator {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultBattleAPIBaseURL
	}
	return &httpBattleCreator{
		baseURL: strings.TrimRight(baseURL, "/"),
		client: &http.Client{
			Timeout: battleCreateTimeout,
		},
	}
}

func (c *httpBattleCreator) CreateBattle(ctx context.Context, playerAID string, playerBID string, playerATermIDs []string, playerBTermIDs []string) (string, error) {
	payload, err := json.Marshal(map[string]any{
		"playerAId":     playerAID,
		"playerBId":     playerBID,
		"playerATermIds": playerATermIDs,
		"playerBTermIds": playerBTermIDs,
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/dev/battles", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errPayload struct {
			Error string `json:"error"`
		}
		if unmarshalErr := json.Unmarshal(body, &errPayload); unmarshalErr == nil && strings.TrimSpace(errPayload.Error) != "" {
			return "", errors.New(errPayload.Error)
		}
		return "", fmt.Errorf("battle creation failed with status %d", resp.StatusCode)
	}

	var successPayload struct {
		BattleID string `json:"battleId"`
	}
	if err := json.Unmarshal(body, &successPayload); err != nil {
		return "", err
	}
	if strings.TrimSpace(successPayload.BattleID) == "" {
		return "", fmt.Errorf("battle creation response missing battleId")
	}
	return successPayload.BattleID, nil
}

func (h *worldHub) handleBattleInviteRequest(cmd battleInviteRequestCommand) {
	inviterID := strings.TrimSpace(cmd.client.playerID)
	targetID := strings.TrimSpace(cmd.targetPlayerID)
	selectedTermIDs := normalizeSelectedTermIDs(cmd.selectedTermIDs)
	if inviterID == "" {
		h.sendBattleInviteFailure(cmd.client, "", "world: player not registered")
		return
	}
	if targetID == "" {
		h.sendBattleInviteFailure(cmd.client, "", "world: targetPlayerId is required")
		return
	}
	if inviterID == targetID {
		h.sendBattleInviteFailure(cmd.client, "", "world: cannot invite yourself")
		return
	}
	if !isBattleEligiblePlayerID(inviterID) || !isBattleEligiblePlayerID(targetID) {
		h.sendBattleInviteFailure(cmd.client, "", "world: invite requires battle-eligible UUID user IDs")
		return
	}

	targetClient, ok := h.playerToClient[targetID]
	if !ok {
		h.sendBattleInviteFailure(cmd.client, "", "world: target player is not connected")
		return
	}
	if _, busy := h.pendingInvite[inviterID]; busy {
		h.sendBattleInviteFailure(cmd.client, "", "world: you already have a pending invite")
		return
	}
	if _, busy := h.pendingInvite[targetID]; busy {
		h.sendBattleInviteFailure(cmd.client, "", "world: target already has a pending invite")
		return
	}
	if !h.playersInBattleRange(inviterID, targetID) {
		h.sendBattleInviteFailure(cmd.client, "", "world: target is not in battle range")
		return
	}

	now := h.now().UTC()
	inviteID := fmt.Sprintf("invite-%d", battleInviteSeq.Add(1))
	invite := battleInvite{
		ID:           inviteID,
		FromPlayerID: inviterID,
		ToPlayerID:   targetID,
		FromTermIDs:  selectedTermIDs,
		CreatedAt:    now,
		ExpiresAt:    now.Add(battleInviteTTL),
		Status:       battleInvitePending,
	}
	h.invites[inviteID] = invite
	h.pendingInvite[inviterID] = inviteID
	h.pendingInvite[targetID] = inviteID

	expiresAt := invite.ExpiresAt.Format(time.RFC3339)
	h.sendToClient(cmd.client, wsServerMessage{
		Type:       "battle_invite_pending",
		InviteID:   inviteID,
		ToPlayerID: targetID,
		ExpiresAt:  expiresAt,
	})
	h.sendToClient(targetClient, wsServerMessage{
		Type:         "battle_invite_received",
		InviteID:     inviteID,
		FromPlayerID: inviterID,
		ExpiresAt:    expiresAt,
	})
}

func (h *worldHub) handleBattleInviteResponse(cmd battleInviteResponseCommand) {
	responderID := strings.TrimSpace(cmd.client.playerID)
	inviteID := strings.TrimSpace(cmd.inviteID)
	if responderID == "" {
		h.sendBattleInviteFailure(cmd.client, inviteID, "world: player not registered")
		return
	}
	if inviteID == "" {
		h.sendBattleInviteFailure(cmd.client, inviteID, "world: inviteId is required")
		return
	}

	invite, ok := h.invites[inviteID]
	if !ok {
		h.sendBattleInviteFailure(cmd.client, inviteID, "world: invite not found")
		return
	}
	if invite.Status != battleInvitePending {
		h.sendBattleInviteFailure(cmd.client, inviteID, "world: invite is no longer pending")
		return
	}
	if invite.ToPlayerID != responderID {
		h.sendBattleInviteFailure(cmd.client, inviteID, "world: only invited player can respond")
		return
	}

	now := h.now().UTC()
	if !now.Before(invite.ExpiresAt) {
		invite.Status = battleInviteExpired
		h.invites[inviteID] = invite
		h.notifyInviteExpired(invite)
		h.clearInvite(inviteID)
		return
	}

	if !cmd.accept {
		invite.Status = battleInviteRejected
		h.invites[inviteID] = invite
		if fromClient, exists := h.playerToClient[invite.FromPlayerID]; exists {
			h.sendToClient(fromClient, wsServerMessage{
				Type:       "battle_invite_rejected",
				InviteID:   inviteID,
				ByPlayerID: responderID,
			})
		}
		h.clearInvite(inviteID)
		return
	}

	selectedTermIDs := normalizeSelectedTermIDs(cmd.selectedTermIDs)
	if len(selectedTermIDs) > 0 {
		invite.ToTermIDs = selectedTermIDs
	}

	if h.battleCreator == nil {
		h.sendInviteFailedToParticipants(invite, "world: battle creation service is unavailable")
		h.clearInvite(inviteID)
		return
	}

	invite.Status = battleInviteAccepted
	h.invites[inviteID] = invite

	go func(inv battleInvite) {
		ctx, cancel := context.WithTimeout(context.Background(), battleCreateTimeout)
		defer cancel()
		battleID, err := h.battleCreator.CreateBattle(ctx, inv.FromPlayerID, inv.ToPlayerID, inv.FromTermIDs, inv.ToTermIDs)
		h.battleCreated <- battleInviteCreatedCommand{
			inviteID: inv.ID,
			battleID: strings.TrimSpace(battleID),
			err:      err,
		}
	}(invite)
}

func (h *worldHub) handleBattleInviteCreated(cmd battleInviteCreatedCommand) {
	invite, ok := h.invites[cmd.inviteID]
	if !ok {
		return
	}
	if invite.Status != battleInviteAccepted {
		return
	}

	if cmd.err != nil {
		h.sendInviteFailedToParticipants(invite, fmt.Sprintf("world: failed to create battle: %v", cmd.err))
		h.clearInvite(cmd.inviteID)
		return
	}
	if cmd.battleID == "" {
		h.sendInviteFailedToParticipants(invite, "world: battle creation returned empty battleId")
		h.clearInvite(cmd.inviteID)
		return
	}

	msg := wsServerMessage{
		Type:      "battle_invite_accepted",
		InviteID:  invite.ID,
		BattleID:  cmd.battleID,
		PlayerAID: invite.FromPlayerID,
		PlayerBID: invite.ToPlayerID,
	}
	if fromClient, exists := h.playerToClient[invite.FromPlayerID]; exists {
		h.sendToClient(fromClient, msg)
	}
	if toClient, exists := h.playerToClient[invite.ToPlayerID]; exists {
		h.sendToClient(toClient, msg)
	}
	h.clearInvite(cmd.inviteID)
}

func (h *worldHub) expirePendingInvites(now time.Time) {
	if len(h.invites) == 0 {
		return
	}
	expiredIDs := make([]string, 0, len(h.invites))
	for inviteID, invite := range h.invites {
		if invite.Status != battleInvitePending {
			continue
		}
		if now.Before(invite.ExpiresAt) {
			continue
		}
		invite.Status = battleInviteExpired
		h.invites[inviteID] = invite
		h.notifyInviteExpired(invite)
		expiredIDs = append(expiredIDs, inviteID)
	}
	for _, inviteID := range expiredIDs {
		h.clearInvite(inviteID)
	}
}

func (h *worldHub) notifyInviteExpired(invite battleInvite) {
	msg := wsServerMessage{
		Type:     "battle_invite_expired",
		InviteID: invite.ID,
	}
	if fromClient, exists := h.playerToClient[invite.FromPlayerID]; exists {
		h.sendToClient(fromClient, msg)
	}
	if toClient, exists := h.playerToClient[invite.ToPlayerID]; exists {
		h.sendToClient(toClient, msg)
	}
}

func (h *worldHub) clearInvite(inviteID string) {
	invite, ok := h.invites[inviteID]
	if !ok {
		return
	}
	if currentID, exists := h.pendingInvite[invite.FromPlayerID]; exists && currentID == inviteID {
		delete(h.pendingInvite, invite.FromPlayerID)
	}
	if currentID, exists := h.pendingInvite[invite.ToPlayerID]; exists && currentID == inviteID {
		delete(h.pendingInvite, invite.ToPlayerID)
	}
	delete(h.invites, inviteID)
}

func (h *worldHub) cancelInvitesForPlayer(playerID string, reason string) {
	if playerID == "" || len(h.invites) == 0 {
		return
	}

	toClear := make([]string, 0, len(h.invites))
	for inviteID, invite := range h.invites {
		if invite.FromPlayerID != playerID && invite.ToPlayerID != playerID {
			continue
		}
		otherID := invite.FromPlayerID
		if otherID == playerID {
			otherID = invite.ToPlayerID
		}
		if otherClient, exists := h.playerToClient[otherID]; exists {
			h.sendToClient(otherClient, wsServerMessage{
				Type:     "battle_invite_failed",
				InviteID: invite.ID,
				Reason:   reason,
			})
		}
		toClear = append(toClear, inviteID)
	}
	for _, inviteID := range toClear {
		h.clearInvite(inviteID)
	}
}

func (h *worldHub) sendBattleInviteFailure(client *wsClient, inviteID string, reason string) {
	h.sendToClient(client, wsServerMessage{
		Type:     "battle_invite_failed",
		InviteID: inviteID,
		Reason:   reason,
	})
}

func (h *worldHub) sendInviteFailedToParticipants(invite battleInvite, reason string) {
	msg := wsServerMessage{
		Type:     "battle_invite_failed",
		InviteID: invite.ID,
		Reason:   reason,
	}
	if fromClient, exists := h.playerToClient[invite.FromPlayerID]; exists {
		h.sendToClient(fromClient, msg)
	}
	if toClient, exists := h.playerToClient[invite.ToPlayerID]; exists {
		h.sendToClient(toClient, msg)
	}
}

func (h *worldHub) playersInBattleRange(playerAID string, playerBID string) bool {
	a, ok := h.world.GetPlayer(playerAID)
	if !ok {
		return false
	}
	b, ok := h.world.GetPlayer(playerBID)
	if !ok {
		return false
	}
	distance := math.Hypot(float64(a.Tile.X-b.Tile.X), float64(a.Tile.Y-b.Tile.Y))
	return distance <= battleInviteMaxDistance
}

func isBattleEligiblePlayerID(playerID string) bool {
	return uuidLikePattern.MatchString(strings.TrimSpace(playerID))
}

func normalizeSelectedTermIDs(raw []string) []string {
	if len(raw) == 0 {
		return nil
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
	return out
}
