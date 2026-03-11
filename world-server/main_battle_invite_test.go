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

type fakeBattleCreator struct {
	battleID string
	err      error
	calls    int
	lastA    string
	lastB    string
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

func setupInviteHub(t *testing.T, now time.Time, creator battleCreator) (*worldHub, *wsClient, *wsClient) {
	t.Helper()
	current := now
	return setupInviteHubWithClock(t, &current, creator)
}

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
