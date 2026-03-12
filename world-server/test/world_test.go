package main_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Test organization for TAs:
// 1. This file is a public websocket integration smoke test.
// 2. It launches the real world-server process and talks only through /health and /ws.
// 3. It complements the larger black-box and stress tests in the same directory.

// Purpose: Validate the basic multiplayer websocket flow through the server's public API.
// Setup: Launch `go run .` as a subprocess, wait for /health, and connect three websocket clients at deterministic spawn coordinates.
// Inputs: Each client sends one input message with down=true.
// Oracle: All clients observe the same authoritative snapshot and tick after the movement is processed.
func TestWorldServer_WS_ThreeClientsFixedSpawn_MoveDown_SameSnapshot(t *testing.T) {
	port := reserveTCPPort(t)
	serverURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	wsHost := fmt.Sprintf("127.0.0.1:%d", port)

	processCtx, processCancel := context.WithCancel(context.Background())
	defer processCancel()

	cmd := exec.CommandContext(processCtx, "go", "run", ".")
	cmd.Dir = ".."
	cmd.Env = append(
		os.Environ(),
		"PORT="+strconv.Itoa(port),
		"WORLD_WIDTH=8",
		"WORLD_HEIGHT=8",
		"WORLD_TICK_MS=80",
		"WORLD_MAP_FILE=",
		"WILD_POKEMON_MAX_ACTIVE=0",
	)

	logBuffer := &synchronizedBuffer{}
	cmd.Stdout = logBuffer
	cmd.Stderr = logBuffer

	if err := cmd.Start(); err != nil {
		t.Fatalf("start world-server process: %v", err)
	}
	defer func() {
		processCancel()
		_ = waitForCommandExit(cmd, 5*time.Second)
	}()

	waitForHealthEndpoint(t, serverURL, 15*time.Second, logBuffer)

	type simClient struct {
		id    string
		spawn tilePos
		conn  *websocket.Conn
	}

	clients := []simClient{
		{id: "p3", spawn: tilePos{X: 0, Y: 1}},
		{id: "p2", spawn: tilePos{X: 0, Y: 2}},
		{id: "p1", spawn: tilePos{X: 0, Y: 3}},
	}

	for i := range clients {
		conn := dialWSClient(t, wsHost, clients[i].id, clients[i].spawn)
		clients[i].conn = conn
		t.Cleanup(func() { _ = conn.Close() })
		waitForPlayerAdded(t, conn, clients[i].id, clients[i].spawn, 5*time.Second, logBuffer)
	}

	downInputPayload, err := json.Marshal(map[string]any{
		"type": "input",
		"input": map[string]bool{
			"down": true,
		},
	})
	if err != nil {
		t.Fatalf("marshal input payload: %v", err)
	}

	for _, client := range clients {
		if err := client.conn.WriteMessage(websocket.TextMessage, downInputPayload); err != nil {
			t.Fatalf("send input for %s: %v", client.id, err)
		}
	}

	expectedTiles := map[string]tilePos{
		"p3": {X: 0, Y: 2},
		"p2": {X: 0, Y: 3},
		"p1": {X: 0, Y: 4},
	}

	var baselineTick uint64
	var baselineSnapshot wsSnapshot

	for i, client := range clients {
		tick, snapshot := waitForTickSnapshotWithTiles(t, client.conn, expectedTiles, 6*time.Second, logBuffer)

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
