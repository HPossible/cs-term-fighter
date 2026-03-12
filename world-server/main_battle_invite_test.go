package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	gamemap "cs-term-fighter/backend/map"
)

const (
	testPlayerAID = "11111111-1111-1111-1111-111111111111"
	testPlayerBID = "22222222-2222-2222-2222-222222222222"
	testPlayerCID = "33333333-3333-3333-3333-333333333333"
)

// Test organization for TAs:
// 1. Happy-path invite creation, rejection, and acceptance.
// 2. Expiration behavior under a controlled clock.
// 3. Validation failures before the backend battle API is called.

type fakeBattleCreator struct {
	battleID   string
	err        error
	calls      int
	lastA      string
	lastB      string
	lastATerms []string
	lastBTerms []string
}

func (f *fakeBattleCreator) CreateBattle(_ context.Context, playerAID string, playerBID string, playerATermIDs []string, playerBTermIDs []string) (string, error) {
	f.calls++
	f.lastA = playerAID
	f.lastB = playerBID
	f.lastATerms = append([]string(nil), playerATermIDs...)
	f.lastBTerms = append([]string(nil), playerBTermIDs...)
	return f.battleID, f.err
}

// Purpose: Verify the happy path for creating a pending PvP invite.
// Setup: Create a hub with two nearby players and a fake battle creator.
// Inputs: Player A sends a battle_invite_request targeting player B.
// Oracle: The hub stores exactly one pending invite and each side receives the correct invite message.
func TestWorldHub_BattleInviteRequestSuccess(t *testing.T) {
	now := time.Date(2026, time.January, 2, 15, 0, 0, 0, time.UTC)
	creator := &fakeBattleCreator{battleID: "battle-1"}
	hub, aClient, bClient := setupInviteHub(t, now, creator)

	hub.handleBattleInviteRequest(battleInviteRequestCommand{
		client:         aClient,
		targetPlayerID: testPlayerBID,
	})

	if len(hub.invites) != 1 {
		t.Fatalf("expected exactly one pending invite, got %d", len(hub.invites))
	}
	if hub.pendingInvite[testPlayerAID] == "" || hub.pendingInvite[testPlayerBID] == "" {
		t.Fatalf("expected pending invite index for both players")
	}

	msgA := mustReadWSMessage(t, aClient)
	if msgA.Type != "battle_invite_pending" {
		t.Fatalf("expected pending message for inviter, got %s", msgA.Type)
	}
	msgB := mustReadWSMessage(t, bClient)
	if msgB.Type != "battle_invite_received" {
		t.Fatalf("expected invite_received for target, got %s", msgB.Type)
	}
}

// Purpose: Verify that rejecting an invite notifies the inviter and cleans up hub state.
// Setup: Create one pending invite from player A to player B.
// Inputs: Player B sends battle_invite_response with accept=false.
// Oracle: Player A receives battle_invite_rejected and the invite map becomes empty.
func TestWorldHub_BattleInviteRejectNotifiesInviter(t *testing.T) {
	now := time.Date(2026, time.January, 2, 15, 5, 0, 0, time.UTC)
	creator := &fakeBattleCreator{battleID: "battle-2"}
	hub, aClient, bClient := setupInviteHub(t, now, creator)

	hub.handleBattleInviteRequest(battleInviteRequestCommand{
		client:          aClient,
		targetPlayerID:  testPlayerBID,
		selectedTermIDs: []string{"term-a1", "term-a2"},
	})
	inviteID := hub.pendingInvite[testPlayerAID]
	_ = mustReadWSMessage(t, aClient)
	_ = mustReadWSMessage(t, bClient)

	hub.handleBattleInviteResponse(battleInviteResponseCommand{
		client:   bClient,
		inviteID: inviteID,
		accept:   false,
	})

	msg := mustReadWSMessage(t, aClient)
	if msg.Type != "battle_invite_rejected" {
		t.Fatalf("expected battle_invite_rejected, got %s", msg.Type)
	}
	if len(hub.invites) != 0 {
		t.Fatalf("expected invite cleanup after rejection")
	}
}

// Purpose: Verify that accepting an invite calls the backend creator once and notifies both participants.
// Setup: Create one pending invite and inject selected term IDs for both sides.
// Inputs: Player B accepts the invite, then the async battleCreated command is handled.
// Oracle: The fake battle creator receives the expected player and term IDs, and both clients receive battle_invite_accepted with the same battleId.
func TestWorldHub_BattleInviteAcceptCreatesBattleAndNotifiesBoth(t *testing.T) {
	now := time.Date(2026, time.January, 2, 15, 10, 0, 0, time.UTC)
	creator := &fakeBattleCreator{battleID: "battle-accepted"}
	hub, aClient, bClient := setupInviteHub(t, now, creator)

	hub.handleBattleInviteRequest(battleInviteRequestCommand{
		client:          aClient,
		targetPlayerID:  testPlayerBID,
		selectedTermIDs: []string{"term-a1", "term-a2"},
	})
	inviteID := hub.pendingInvite[testPlayerAID]
	_ = mustReadWSMessage(t, aClient)
	_ = mustReadWSMessage(t, bClient)

	hub.handleBattleInviteResponse(battleInviteResponseCommand{
		client:          bClient,
		inviteID:        inviteID,
		accept:          true,
		selectedTermIDs: []string{"term-b1"},
	})

	var created battleInviteCreatedCommand
	select {
	case created = <-hub.battleCreated:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for async battle create result")
	}
	hub.handleBattleInviteCreated(created)

	msgA := mustReadWSMessage(t, aClient)
	msgB := mustReadWSMessage(t, bClient)
	if msgA.Type != "battle_invite_accepted" || msgB.Type != "battle_invite_accepted" {
		t.Fatalf("expected accepted messages, got %s and %s", msgA.Type, msgB.Type)
	}
	if msgA.BattleID != "battle-accepted" || msgB.BattleID != "battle-accepted" {
		t.Fatalf("expected shared battle id battle-accepted")
	}
	if creator.calls != 1 {
		t.Fatalf("expected exactly one battle creation call, got %d", creator.calls)
	}
	if creator.lastA != testPlayerAID || creator.lastB != testPlayerBID {
		t.Fatalf("unexpected battle creation args: %s vs %s", creator.lastA, creator.lastB)
	}
	if len(creator.lastATerms) != 2 || creator.lastATerms[0] != "term-a1" || creator.lastATerms[1] != "term-a2" {
		t.Fatalf("unexpected player A term ids: %#v", creator.lastATerms)
	}
	if len(creator.lastBTerms) != 1 || creator.lastBTerms[0] != "term-b1" {
		t.Fatalf("unexpected player B term ids: %#v", creator.lastBTerms)
	}
}

// Purpose: Verify invite expiration behavior under a deterministic clock.
// Setup: Create a hub whose now() function reads from a mutable test timestamp.
// Inputs: Create one invite, advance time beyond battleInviteTTL, expire invites, then attempt a late accept.
// Oracle: Both players receive battle_invite_expired and the late response is rejected with battle_invite_failed.
func TestWorldHub_BattleInviteExpiryAndLateAccept(t *testing.T) {
	now := time.Date(2026, time.January, 2, 15, 20, 0, 0, time.UTC)
	creator := &fakeBattleCreator{battleID: "battle-expire"}
	current := now
	hub, aClient, bClient := setupInviteHubWithClock(t, &current, creator)

	hub.handleBattleInviteRequest(battleInviteRequestCommand{client: aClient, targetPlayerID: testPlayerBID})
	inviteID := hub.pendingInvite[testPlayerAID]
	_ = mustReadWSMessage(t, aClient)
	_ = mustReadWSMessage(t, bClient)

	current = now.Add(battleInviteTTL + time.Second)
	hub.expirePendingInvites(current)

	msgA := mustReadWSMessage(t, aClient)
	msgB := mustReadWSMessage(t, bClient)
	if msgA.Type != "battle_invite_expired" || msgB.Type != "battle_invite_expired" {
		t.Fatalf("expected invite_expired messages, got %s and %s", msgA.Type, msgB.Type)
	}

	hub.handleBattleInviteResponse(battleInviteResponseCommand{
		client:   bClient,
		inviteID: inviteID,
		accept:   true,
	})
	lateMsg := mustReadWSMessage(t, bClient)
	if lateMsg.Type != "battle_invite_failed" {
		t.Fatalf("expected failure for late response, got %s", lateMsg.Type)
	}
}

// Purpose: Verify early validation failures before invite creation or backend battle creation occurs.
// Setup: Create a hub with players A and B nearby, then add a distant player C.
// Inputs: Self invite, disconnected target, out-of-range target, and duplicate pending invite.
// Oracle: Each invalid request produces battle_invite_failed instead of creating or mutating an active battle.
func TestWorldHub_BattleInviteValidationFailures(t *testing.T) {
	now := time.Date(2026, time.January, 2, 15, 30, 0, 0, time.UTC)
	creator := &fakeBattleCreator{battleID: "battle-v"}
	hub, aClient, bClient := setupInviteHub(t, now, creator)

	hub.handleBattleInviteRequest(battleInviteRequestCommand{client: aClient, targetPlayerID: testPlayerAID})
	selfInvite := mustReadWSMessage(t, aClient)
	if selfInvite.Type != "battle_invite_failed" {
		t.Fatalf("expected self-invite failure")
	}

	delete(hub.playerToClient, testPlayerBID)
	hub.handleBattleInviteRequest(battleInviteRequestCommand{client: aClient, targetPlayerID: testPlayerBID})
	disconnected := mustReadWSMessage(t, aClient)
	if disconnected.Type != "battle_invite_failed" {
		t.Fatalf("expected disconnected-target failure")
	}

	hub.playerToClient[testPlayerBID] = bClient
	if _, err := hub.world.AddPlayerAtTile(testPlayerCID, gamemap.TilePos{X: 9, Y: 9}); err != nil {
		t.Fatalf("add far player: %v", err)
	}
	cClient := &wsClient{send: make(chan []byte, 8), playerID: testPlayerCID}
	hub.clients[cClient] = struct{}{}
	hub.playerToClient[testPlayerCID] = cClient

	hub.handleBattleInviteRequest(battleInviteRequestCommand{client: aClient, targetPlayerID: testPlayerCID})
	outOfRange := mustReadWSMessage(t, aClient)
	if outOfRange.Type != "battle_invite_failed" {
		t.Fatalf("expected out-of-range failure")
	}

	hub.handleBattleInviteRequest(battleInviteRequestCommand{client: aClient, targetPlayerID: testPlayerBID})
	_ = mustReadWSMessage(t, aClient)
	_ = mustReadWSMessage(t, bClient)
	hub.handleBattleInviteRequest(battleInviteRequestCommand{client: cClient, targetPlayerID: testPlayerBID})
	duplicate := mustReadWSMessage(t, cClient)
	if duplicate.Type != "battle_invite_failed" {
		t.Fatalf("expected duplicate invite failure")
	}
}

// Helper purpose: Build a hub with a deterministic clock wrapper for invite tests.
func setupInviteHub(t *testing.T, now time.Time, creator battleCreator) (*worldHub, *wsClient, *wsClient) {
	t.Helper()
	current := now
	return setupInviteHubWithClock(t, &current, creator)
}

// Helper purpose: Build a live in-memory worldHub with two nearby connected players ready for invite tests.
func setupInviteHubWithClock(t *testing.T, now *time.Time, creator battleCreator) (*worldHub, *wsClient, *wsClient) {
	t.Helper()

	w, err := gamemap.NewAuthoritativeWorld("invite-world", 12, 12, 1, true, gamemap.AuthoritativeWorldConfig{})
	if err != nil {
		t.Fatalf("create world: %v", err)
	}

	hub := newWorldHubWithConfig("invite-world", w, buildWSMapState(w.Grid()), 100*time.Millisecond, worldHubConfig{
		now:           func() time.Time { return now.UTC() },
		battleCreator: creator,
	})

	aClient := &wsClient{send: make(chan []byte, 16), playerID: testPlayerAID}
	bClient := &wsClient{send: make(chan []byte, 16), playerID: testPlayerBID}
	hub.clients[aClient] = struct{}{}
	hub.clients[bClient] = struct{}{}
	hub.playerToClient[testPlayerAID] = aClient
	hub.playerToClient[testPlayerBID] = bClient

	if _, err := w.AddPlayerAtTile(testPlayerAID, gamemap.TilePos{X: 0, Y: 0}); err != nil {
		t.Fatalf("add player A: %v", err)
	}
	if _, err := w.AddPlayerAtTile(testPlayerBID, gamemap.TilePos{X: 1, Y: 0}); err != nil {
		t.Fatalf("add player B: %v", err)
	}

	return hub, aClient, bClient
}

// Helper purpose: Read and decode one queued wsServerMessage from a fake client channel.
func mustReadWSMessage(t *testing.T, client *wsClient) wsServerMessage {
	t.Helper()

	select {
	case payload := <-client.send:
		var msg wsServerMessage
		if err := json.Unmarshal(payload, &msg); err != nil {
			t.Fatalf("decode ws payload: %v", err)
		}
		return msg
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for ws message")
		return wsServerMessage{}
	}
}
