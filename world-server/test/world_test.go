package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	gamemap "cs-term-fighter/backend/map"

	"github.com/gorilla/websocket"
)


// This case test simulating three players spawned at fixed position [(0,1), (0,2), (0,3)], all moved down one position
// Then compared the snapshot received for each client at the next tick
func TestWorldServer_WS_ThreeClientsFixedSpawn_MoveDown_SameSnapshot(t *testing.T) {
	playerSeq.Store(0)

	world, err := gamemap.NewAuthoritativeWorld(
		"test-world",
		8,
		8,
		1,
		true,
		gamemap.AuthoritativeWorldConfig{},
	)
	if err != nil {
		t.Fatalf("create world: %v", err)
	}

	hub := newWorldHub("test-world", world, buildWSMapState(world.Grid()), 50*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.run(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", makeWSHandler(hub))
	server := httptest.NewServer(mux)
	defer server.Close()

	wsBaseURL := "ws" + strings.TrimPrefix(server.URL, "http")

	type simClient struct {
		id    string
		spawn gamemap.TilePos
		conn  *websocket.Conn
	}

	// IDs are reversed relative to Y so deterministic ID ordering resolves moves bottom->top.
	clients := []simClient{
		{id: "p3", spawn: gamemap.TilePos{X: 0, Y: 1}},
		{id: "p2", spawn: gamemap.TilePos{X: 0, Y: 2}},
		{id: "p1", spawn: gamemap.TilePos{X: 0, Y: 3}},
	}

	for i := range clients {
		conn := mustDialWSClient(t, wsBaseURL, clients[i].id, clients[i].spawn)
		clients[i].conn = conn
		t.Cleanup(func() { _ = conn.Close() })
		mustWaitForPlayerAdded(t, conn, clients[i].id, clients[i].spawn, 3*time.Second)
	}

	downInputPayload, err := json.Marshal(wsClientMessage{
		Type:  "input",
		Input: &wsInputPayload{Down: true},
	})
	if err != nil {
		t.Fatalf("marshal input payload: %v", err)
	}

	for _, client := range clients {
		if err := client.conn.WriteMessage(websocket.TextMessage, downInputPayload); err != nil {
			t.Fatalf("send input for %s: %v", client.id, err)
		}
	}

	expectedTiles := map[string]gamemap.TilePos{
		"p3": {X: 0, Y: 2},
		"p2": {X: 0, Y: 3},
		"p1": {X: 0, Y: 4},
	}

	var baselineTick uint64
	var baselineSnapshot gamemap.WorldSnapshot

	for i, client := range clients {
		tick, snapshot := mustWaitForExpectedTickSnapshot(t, client.conn, expectedTiles, 4*time.Second)

		if i == 0 {
			baselineTick = tick
			baselineSnapshot = snapshot
			continue
		}

		if tick != baselineTick {
			t.Fatalf("tick mismatch for %s: got %d, want %d", client.id, tick, baselineTick)
		}
		if !reflect.DeepEqual(snapshot, baselineSnapshot) {
			t.Fatalf("snapshot mismatch for %s", client.id)
		}
	}
}

func mustDialWSClient(t *testing.T, wsBaseURL, playerID string, spawn gamemap.TilePos) *websocket.Conn {
	t.Helper()

	// Go dictionary initialization
	values := url.Values{}
	values.Set("playerId", playerID)
	values.Set("spawnX", strconv.Itoa(spawn.X))
	values.Set("spawnY", strconv.Itoa(spawn.Y))

	wsURL := fmt.Sprintf("%s/ws?%s", wsBaseURL, values.Encode())
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial websocket for %s: %v", playerID, err)
	}
	return conn
}

func mustWaitForPlayerAdded(t *testing.T, conn *websocket.Conn, playerID string, spawn gamemap.TilePos, timeout time.Duration) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	_ = conn.SetReadDeadline(deadline)

	for {
		msg := mustReadServerMessage(t, conn)

		switch msg.Type {
		case "connected":
			continue
		case "player_added":
			if msg.PlayerID != playerID {
				t.Fatalf("unexpected player id: got %q, want %q", msg.PlayerID, playerID)
			}
			if msg.Player == nil {
				t.Fatalf("player_added for %s has nil player payload", playerID)
			}
			if msg.Player.Tile != spawn {
				t.Fatalf("spawn mismatch for %s: got %+v, want %+v", playerID, msg.Player.Tile, spawn)
			}
			return
		case "error":
			t.Fatalf("server error while waiting player_added for %s: %s", playerID, msg.Error)
		default:
			continue
		}
	}
}

func mustWaitForExpectedTickSnapshot(
	t *testing.T,
	conn *websocket.Conn,
	expectedTiles map[string]gamemap.TilePos,
	timeout time.Duration,
) (uint64, gamemap.WorldSnapshot) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	_ = conn.SetReadDeadline(deadline)

	for {
		msg := mustReadServerMessage(t, conn)

		if msg.Type == "error" {
			t.Fatalf("server error while waiting world_tick: %s", msg.Error)
		}
		if msg.Type != "world_tick" || msg.Snapshot == nil {
			continue
		}

		if snapshotMatchesTiles(*msg.Snapshot, expectedTiles) {
			return msg.Tick, *msg.Snapshot
		}
	}
}

func snapshotMatchesTiles(snapshot gamemap.WorldSnapshot, expected map[string]gamemap.TilePos) bool {
	if len(snapshot.Players) != len(expected) {
		return false
	}

	got := make(map[string]gamemap.TilePos, len(snapshot.Players))
	for _, player := range snapshot.Players {
		got[player.ID] = player.Tile
	}

	for id, tile := range expected {
		gotTile, ok := got[id]
		if !ok {
			return false
		}
		if gotTile != tile {
			return false
		}
	}

	return true
}

func mustReadServerMessage(t *testing.T, conn *websocket.Conn) wsServerMessage {
	t.Helper()

	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read websocket message: %v", err)
	}

	var msg wsServerMessage
	if err := json.Unmarshal(payload, &msg); err != nil {
		t.Fatalf("decode websocket message: %v", err)
	}

	return msg
}
