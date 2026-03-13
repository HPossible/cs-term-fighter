package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Test organization for TAs:
// 1. Boot a real world-server process on an ephemeral port.
// 2. Wait for the public /health endpoint as the readiness gate.
// 3. Drive the public /ws websocket API with multiple clients and compare their authoritative snapshots.

type tilePos struct {
	X int `json:"X"`
	Y int `json:"Y"`
}

type wsServerPlayerState struct {
	ID   string  `json:"ID"`
	Tile tilePos `json:"Tile"`
}

type wsSnapshotOccupancy struct {
	Tile      tilePos  `json:"Tile"`
	PlayerIDs []string `json:"PlayerIDs"`
}

type wsSnapshot struct {
	Tick      uint64                `json:"Tick"`
	UpdatedAt string                `json:"UpdatedAt"`
	Players   []wsServerPlayerState `json:"Players"`
	Occupancy []wsSnapshotOccupancy `json:"Occupancy"`
}

type wsServerMessage struct {
	Type     string               `json:"type"`
	Error    string               `json:"error"`
	PlayerID string               `json:"playerId"`
	Player   *wsServerPlayerState `json:"player"`
	Snapshot *wsSnapshot          `json:"snapshot"`
	Tick     uint64               `json:"tick"`
}

type synchronizedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *synchronizedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *synchronizedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Purpose: Validate the behavior of the real executable rather than only in-memory handler tests.
// Setup: Launch `go run .` as a subprocess, wait for /health to report ready, and connect three websocket clients with deterministic spawn coordinates.
// Inputs: Each client sends one input message with down=true.
// Oracle: All three clients eventually receive the same authoritative world_tick snapshot at the same tick with the expected post-move tiles.
func TestWorldServerBlackBox_ThreeClientsFixedSpawn_MoveDown_SameSnapshot(t *testing.T) {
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

	type simulatedClient struct {
		id    string
		spawn tilePos
		conn  *websocket.Conn
	}

	clients := []simulatedClient{
		{id: "c", spawn: tilePos{X: 0, Y: 1}},
		{id: "b", spawn: tilePos{X: 0, Y: 2}},
		{id: "a", spawn: tilePos{X: 0, Y: 3}},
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
		"c": {X: 0, Y: 2},
		"b": {X: 0, Y: 3},
		"a": {X: 0, Y: 4},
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

// Helper purpose: Reserve an ephemeral localhost TCP port before starting the subprocess.
func reserveTCPPort(t *testing.T) int {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve tcp port: %v", err)
	}
	defer ln.Close()

	return ln.Addr().(*net.TCPAddr).Port
}

// Helper purpose: Wait for the spawned process to exit and force-kill it if it exceeds the timeout.
func waitForCommandExit(cmd *exec.Cmd, timeout time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}

	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		return errors.New("process did not exit after kill")
	}
}

// Helper purpose: Poll the public /health endpoint until the server is ready or fail with captured logs.
func waitForHealthEndpoint(t *testing.T, baseURL string, timeout time.Duration, logs *synchronizedBuffer) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 500 * time.Millisecond}

	for time.Now().Before(deadline) {
		resp, err := client.Get(baseURL + "/health")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("world-server did not become healthy before timeout\nlogs:\n%s", logs.String())
}

// Helper purpose: Open one real websocket client against the running process using deterministic spawn coordinates.
func dialWSClient(t *testing.T, host, playerID string, spawn tilePos) *websocket.Conn {
	t.Helper()

	values := url.Values{}
	values.Set("playerId", playerID)
	values.Set("spawnX", strconv.Itoa(spawn.X))
	values.Set("spawnY", strconv.Itoa(spawn.Y))

	wsURL := url.URL{
		Scheme:   "ws",
		Host:     host,
		Path:     "/ws",
		RawQuery: values.Encode(),
	}

	conn, _, err := websocket.DefaultDialer.Dial(wsURL.String(), nil)
	if err != nil {
		t.Fatalf("dial websocket for %s: %v", playerID, err)
	}
	return conn
}

// Helper purpose: Wait for the server's player_added acknowledgement and validate deterministic registration.
func waitForPlayerAdded(
	t *testing.T,
	conn *websocket.Conn,
	playerID string,
	spawn tilePos,
	timeout time.Duration,
	logs *synchronizedBuffer,
) {
	t.Helper()

	deadline := time.Now().Add(timeout)

	for {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for player_added for %s\nlogs:\n%s", playerID, logs.String())
		}

		msg, err := readServerMessage(conn, boundedReadTimeout(time.Until(deadline)))
		if err != nil {
			if isTimeoutError(err) {
				continue
			}
			t.Fatalf("read websocket message while waiting for %s: %v\nlogs:\n%s", playerID, err, logs.String())
		}

		switch msg.Type {
		case "connected":
			continue
		case "player_added":
			if msg.PlayerID != playerID {
				t.Fatalf("player id mismatch: got %q, want %q", msg.PlayerID, playerID)
			}
			if msg.Player == nil {
				t.Fatalf("missing player payload for %s", playerID)
			}
			if msg.Player.Tile != spawn {
				t.Fatalf("spawn mismatch for %s: got %+v, want %+v", playerID, msg.Player.Tile, spawn)
			}
			return
		case "error":
			t.Fatalf("server reported error for %s: %s\nlogs:\n%s", playerID, msg.Error, logs.String())
		default:
			continue
		}
	}
}

// Helper purpose: Wait until the server broadcasts a world_tick snapshot matching the expected player tiles.
func waitForTickSnapshotWithTiles(
	t *testing.T,
	conn *websocket.Conn,
	expectedTiles map[string]tilePos,
	timeout time.Duration,
	logs *synchronizedBuffer,
) (uint64, wsSnapshot) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	var lastTick uint64
	var lastSnapshot *wsSnapshot

	for {
		if time.Now().After(deadline) {
			t.Fatalf(
				"timed out waiting for expected world_tick; lastTick=%d lastSnapshot=%+v\nlogs:\n%s",
				lastTick,
				lastSnapshot,
				logs.String(),
			)
		}

		msg, err := readServerMessage(conn, boundedReadTimeout(time.Until(deadline)))
		if err != nil {
			if isTimeoutError(err) {
				continue
			}
			t.Fatalf("read websocket message while waiting world_tick: %v\nlogs:\n%s", err, logs.String())
		}

		if msg.Type == "error" {
			t.Fatalf("server reported error while waiting for world_tick: %s\nlogs:\n%s", msg.Error, logs.String())
		}
		if msg.Type != "world_tick" || msg.Snapshot == nil {
			continue
		}

		lastTick = msg.Tick
		lastSnapshot = msg.Snapshot

		if snapshotHasExpectedTiles(*msg.Snapshot, expectedTiles) {
			return msg.Tick, *msg.Snapshot
		}
	}
}

// Helper purpose: Compare one decoded snapshot against the expected player-to-tile mapping.
func snapshotHasExpectedTiles(snapshot wsSnapshot, expected map[string]tilePos) bool {
	if len(snapshot.Players) != len(expected) {
		return false
	}

	got := make(map[string]tilePos, len(snapshot.Players))
	for _, player := range snapshot.Players {
		got[player.ID] = player.Tile
	}

	for id, expectedTile := range expected {
		gotTile, ok := got[id]
		if !ok {
			return false
		}
		if gotTile != expectedTile {
			return false
		}
	}

	return true
}

// Helper purpose: Read and decode one websocket message from the black-box server.
func readServerMessage(conn *websocket.Conn, readTimeout time.Duration) (msg wsServerMessage, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("read websocket message panic: %v", recovered)
		}
	}()

	_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
	_, payload, err := conn.ReadMessage()
	if err != nil {
		return wsServerMessage{}, err
	}

	if err := json.Unmarshal(payload, &msg); err != nil {
		return wsServerMessage{}, fmt.Errorf("decode websocket message: %w payload=%s", err, strings.TrimSpace(string(payload)))
	}

	return msg, nil
}

// Helper purpose: Bound per-read deadlines while still respecting the outer test timeout.
func boundedReadTimeout(remaining time.Duration) time.Duration {
	if remaining <= 0 {
		return 1 * time.Millisecond
	}
	if remaining > 400*time.Millisecond {
		return 400 * time.Millisecond
	}
	return remaining
}

// Helper purpose: Distinguish retryable timeout errors from hard websocket failures.
func isTimeoutError(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
