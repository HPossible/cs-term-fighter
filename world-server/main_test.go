package main

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	gamemap "cs-term-fighter/backend/map"
)

func TestWorldHub_MultiplePlayersJoinWithAutoIDs(t *testing.T) {
	playerSeq.Store(0)
	hub := newTestWorldHub(t)

	const players = 16
	clients := make([]*wsClient, 0, players)
	for i := 0; i < players; i++ {
		clients = append(clients, &wsClient{send: make(chan []byte, 8)})
	}

	var wg sync.WaitGroup
	wg.Add(players)
	for _, c := range clients {
		client := c
		go func() {
			defer wg.Done()
			hub.register <- registerCommand{client: client}
			hub.addPlayer <- addPlayerCommand{client: client}
		}()
	}
	wg.Wait()

	joinedIDs := make(map[string]struct{}, players)
	for _, c := range clients {
		msgA := readServerMessage(t, c)
		msgB := readServerMessage(t, c)

		msgs := []wsServerMessage{msgA, msgB}
		var connectedSeen bool
		var addedMsg *wsServerMessage
		for i := range msgs {
			msg := msgs[i]
			switch msg.Type {
			case "connected":
				connectedSeen = true
				if msg.WorldID != "test-world" {
					t.Fatalf("expected connected worldId test-world, got %q", msg.WorldID)
				}
				if msg.Map == nil {
					t.Fatal("connected message missing map")
				}
				if len(msg.Map.Rows) != msg.Map.Height {
					t.Fatalf("map rows mismatch: got %d rows for height %d", len(msg.Map.Rows), msg.Map.Height)
				}
				if msg.Map.Text == "" {
					t.Fatal("connected message map text should not be empty")
				}
			case "player_added":
				m := msg
				addedMsg = &m
			default:
				t.Fatalf("unexpected message type %q", msg.Type)
			}
		}

		if !connectedSeen {
			t.Fatal("expected connected message")
		}
		if addedMsg == nil {
			t.Fatal("expected player_added message")
		}
		if addedMsg.Player == nil {
			t.Fatal("player_added message missing player payload")
		}
		if !strings.HasPrefix(addedMsg.PlayerID, "p-") {
			t.Fatalf("expected auto player id prefix p-, got %q", addedMsg.PlayerID)
		}
		if _, dup := joinedIDs[addedMsg.PlayerID]; dup {
			t.Fatalf("duplicate player id assigned: %q", addedMsg.PlayerID)
		}
		joinedIDs[addedMsg.PlayerID] = struct{}{}
	}

	snap := hub.world.Snapshot()
	if len(snap.Players) != players {
		t.Fatalf("expected %d players in snapshot, got %d", players, len(snap.Players))
	}
	for _, p := range snap.Players {
		if _, ok := joinedIDs[p.ID]; !ok {
			t.Fatalf("snapshot contains unexpected player id %q", p.ID)
		}
	}
}

func TestWorldHub_DuplicateRequestedIDReturnsError(t *testing.T) {
	playerSeq.Store(0)
	hub := newTestWorldHub(t)

	clientA := &wsClient{send: make(chan []byte, 8)}
	clientB := &wsClient{send: make(chan []byte, 8)}

	hub.register <- registerCommand{client: clientA}
	hub.register <- registerCommand{client: clientB}
	expectMessageType(t, clientA, "connected")
	expectMessageType(t, clientB, "connected")

	hub.addPlayer <- addPlayerCommand{
		client:      clientA,
		requestedID: "same-player",
	}
	hub.addPlayer <- addPlayerCommand{
		client:      clientB,
		requestedID: "same-player",
	}

	added := expectMessageType(t, clientA, "player_added")
	if added.PlayerID != "same-player" {
		t.Fatalf("expected player id same-player, got %q", added.PlayerID)
	}
	if added.Player == nil {
		t.Fatal("player_added message missing player payload")
	}

	errMsg := expectMessageType(t, clientB, "error")
	if !strings.Contains(errMsg.Error, "player already exists") {
		t.Fatalf("expected duplicate player error, got %q", errMsg.Error)
	}

	snap := hub.world.Snapshot()
	if len(snap.Players) != 1 {
		t.Fatalf("expected 1 player in snapshot, got %d", len(snap.Players))
	}
	if snap.Players[0].ID != "same-player" {
		t.Fatalf("expected snapshot player same-player, got %q", snap.Players[0].ID)
	}
}

// Case two player spawned at (0, 0) and (0, 1), after
func TestWorldHub_TwoLocalClientsSeeIdenticalMapAfterBlockedMove(t *testing.T) {
	playerSeq.Store(0)
	hub := newTestWorldHub(t)

	// Constrain world to exactly two walkable tiles: (0,0) and (0,1).
	grid := hub.world.Grid()
	for y := 0; y < grid.H; y++ {
		for x := 0; x < grid.W; x++ {
			grid.SetWalkable(gamemap.TilePos{X: x, Y: y}, false)
		}
	}
	grid.SetWalkable(gamemap.TilePos{X: 0, Y: 0}, true)
	grid.SetWalkable(gamemap.TilePos{X: 0, Y: 1}, true)
	hub.mapState = buildWSMapState(grid)

	localAddr1 := &wsClient{send: make(chan []byte, 8)}
	localAddr2 := &wsClient{send: make(chan []byte, 8)}

	hub.register <- registerCommand{client: localAddr1}
	hub.register <- registerCommand{client: localAddr2}
	expectMessageType(t, localAddr1, "connected")
	expectMessageType(t, localAddr2, "connected")

	hub.addPlayer <- addPlayerCommand{client: localAddr1, requestedID: "local-address-1"}
	hub.addPlayer <- addPlayerCommand{client: localAddr2, requestedID: "local-address-2"}

	added1 := expectMessageType(t, localAddr1, "player_added")
	added2 := expectMessageType(t, localAddr2, "player_added")
	if added1.Player == nil || added2.Player == nil {
		t.Fatal("player_added message missing player payload")
	}

	// Validate initial placement: one at (0,0), one at (0,1).
	tile00 := gamemap.TilePos{X: 0, Y: 0}
	tile01 := gamemap.TilePos{X: 0, Y: 1}
	tiles := map[gamemap.TilePos]int{
		added1.Player.Tile: 1,
		added2.Player.Tile: 1,
	}
	if len(tiles) != 2 || tiles[tile00] != 1 || tiles[tile01] != 1 {
		t.Fatalf("expected initial player tiles to be (0,0) and (0,1), got %v and %v", added1.Player.Tile, added2.Player.Tile)
	}

	// Player A is whichever client started at (0,0).
	playerAID := added1.PlayerID
	playerAClient := localAddr1
	if added2.Player.Tile == tile00 {
		playerAID = added2.PlayerID
		playerAClient = localAddr2
	}

	// Try moving player A down from (0,0) into occupied (0,1).
	hub.setInput <- inputCommand{client: playerAClient, input: gamemap.InDown}
	waitForPlayerInput(t, hub.world, playerAID, gamemap.InDown)

	res := hub.world.Tick(1)
	hub.broadcast(wsServerMessage{
		Type:     "world_tick",
		WorldID:  hub.worldID,
		Tick:     res.Tick,
		Snapshot: &res.Snapshot,
	})

	msg1 := expectMessageType(t, localAddr1, "world_tick")
	msg2 := expectMessageType(t, localAddr2, "world_tick")

	if msg1.WorldID != msg2.WorldID || msg1.Tick != msg2.Tick {
		t.Fatalf("world_tick metadata mismatch: client1=(world=%q tick=%d) client2=(world=%q tick=%d)",
			msg1.WorldID, msg1.Tick, msg2.WorldID, msg2.Tick)
	}
	if !reflect.DeepEqual(msg1.Snapshot, msg2.Snapshot) {
		t.Fatalf("world_tick snapshots differ:\nclient1=%#v\nclient2=%#v", msg1.Snapshot, msg2.Snapshot)
	}
	if msg1.Snapshot == nil {
		t.Fatal("world_tick missing snapshot payload")
	}

	var playerBID string
	if playerAID == added1.PlayerID {
		playerBID = added2.PlayerID
	} else {
		playerBID = added1.PlayerID
	}

	byID := make(map[string]gamemap.PlayerState, len(msg1.Snapshot.Players))
	for _, p := range msg1.Snapshot.Players {
		byID[p.ID] = p
	}
	if byID[playerAID].Tile != tile00 {
		t.Fatalf("expected player A (%q) to remain at (0,0), got %v", playerAID, byID[playerAID].Tile)
	}
	if byID[playerBID].Tile != tile01 {
		t.Fatalf("expected player B (%q) to remain at (0,1), got %v", playerBID, byID[playerBID].Tile)
	}
}

func newTestWorldHub(t *testing.T) *worldHub {
	t.Helper()

	world, err := gamemap.NewAuthoritativeWorld(
		"test-world",
		32,
		32,
		1,
		true,
		gamemap.AuthoritativeWorldConfig{},
	)
	if err != nil {
		t.Fatalf("create world: %v", err)
	}

	hub := newWorldHub("test-world", world, buildWSMapState(world.Grid()), time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		hub.run(ctx)
		close(done)
	}()

	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("world hub did not stop")
		}
	})

	return hub
}

func waitForPlayerInput(t *testing.T, world *gamemap.AuthoritativeWorld, playerID string, want gamemap.InputMask) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p, ok := world.GetPlayer(playerID)
		if ok && p.Input == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for player %q input to become %d", playerID, want)
}

func expectMessageType(t *testing.T, client *wsClient, wantType string) wsServerMessage {
	t.Helper()
	msg := readServerMessage(t, client)
	if msg.Type != wantType {
		t.Fatalf("expected message type %q, got %q", wantType, msg.Type)
	}
	return msg
}

func readServerMessage(t *testing.T, client *wsClient) wsServerMessage {
	t.Helper()
	select {
	case payload, ok := <-client.send:
		if !ok {
			t.Fatal("client send channel closed")
		}

		var msg wsServerMessage
		if err := json.Unmarshal(payload, &msg); err != nil {
			t.Fatalf("unmarshal server message: %v", err)
		}
		return msg
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for server message")
		return wsServerMessage{}
	}
}
