package main_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const runWorldStressEnv = "RUN_WORLD_STRESS_TESTS"
const worldStressCountsEnv = "WORLD_STRESS_PLAYER_COUNTS"

func TestWorldServerBlackBox_ConcurrentPlayers_StressProfiles(t *testing.T) {
	if os.Getenv(runWorldStressEnv) != "1" {
		t.Skipf("set %s=1 to run websocket stress tests", runWorldStressEnv)
	}
	if testing.Short() {
		t.Skip("skipping stress tests in short mode")
	}

	counts, err := parseStressCounts(os.Getenv(worldStressCountsEnv))
	if err != nil {
		t.Fatalf("invalid %s: %v", worldStressCountsEnv, err)
	}

	for _, playerCount := range counts {
		playerCount := playerCount
		t.Run(fmt.Sprintf("%d_players", playerCount), func(t *testing.T) {
			runConcurrentPlayerScenario(t, playerCount)
		})
	}
}

func runConcurrentPlayerScenario(t *testing.T, playerCount int) {
	t.Helper()
	if playerCount < 2 {
		t.Fatalf("playerCount must be >= 2, got %d", playerCount)
	}

	port := reserveTCPPort(t)
	serverURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	wsHost := fmt.Sprintf("127.0.0.1:%d", port)

	gridW, gridH := stressGridSize(playerCount)

	processCtx, processCancel := context.WithCancel(context.Background())
	defer processCancel()

	cmd := exec.CommandContext(processCtx, "go", "run", ".")
	cmd.Dir = "."
	cmd.Env = append(
		os.Environ(),
		"PORT="+strconv.Itoa(port),
		"WORLD_WIDTH="+strconv.Itoa(gridW),
		"WORLD_HEIGHT="+strconv.Itoa(gridH),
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
		_ = waitForCommandExit(cmd, 8*time.Second)
	}()

	waitForHealthEndpoint(t, serverURL, 20*time.Second, logBuffer)

	clients := make([]*websocket.Conn, playerCount)
	spawns := generateStressSpawns(playerCount, gridW)

	var connectWG sync.WaitGroup
	connectErrs := make(chan error, playerCount)

	for i := 0; i < playerCount; i++ {
		i := i
		connectWG.Add(1)
		go func() {
			defer connectWG.Done()
			playerID := fmt.Sprintf("stress-%d", i)
			conn, err := dialWSClientWithError(wsHost, playerID, spawns[i])
			if err != nil {
				connectErrs <- fmt.Errorf("dial %s: %w", playerID, err)
				return
			}
			if err := waitForPlayerAddedWithError(conn, playerID, spawns[i], 8*time.Second); err != nil {
				_ = conn.Close()
				connectErrs <- fmt.Errorf("join %s: %w", playerID, err)
				return
			}
			clients[i] = conn
		}()
	}

	connectWG.Wait()
	close(connectErrs)

	for err := range connectErrs {
		if err != nil {
			for _, conn := range clients {
				if conn != nil {
					_ = conn.Close()
				}
			}
			t.Fatalf("connect phase failed: %v\nlogs:\n%s", err, logBuffer.String())
		}
	}

	for _, conn := range clients {
		conn := conn
		t.Cleanup(func() { _ = conn.Close() })
	}

	var verifyWG sync.WaitGroup
	verifyErrs := make(chan error, playerCount)
	for i := 0; i < playerCount; i++ {
		i := i
		verifyWG.Add(1)
		go func() {
			defer verifyWG.Done()
			snapshot, err := waitForWorldTickWithPlayerCount(clients[i], playerCount, 10*time.Second)
			if err != nil {
				verifyErrs <- fmt.Errorf("snapshot stress-%d: %w", i, err)
				return
			}
			if hasDuplicatePlayers(snapshot.Players) {
				verifyErrs <- fmt.Errorf("snapshot stress-%d: duplicate player ids in snapshot", i)
			}
		}()
	}

	verifyWG.Wait()
	close(verifyErrs)

	for err := range verifyErrs {
		if err != nil {
			t.Fatalf("verification phase failed: %v\nlogs:\n%s", err, logBuffer.String())
		}
	}
}

func parseStressCounts(raw string) ([]int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []int{50, 100, 200}, nil
	}

	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		value, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("invalid integer %q", part)
		}
		if value < 2 {
			return nil, fmt.Errorf("count %d must be >= 2", value)
		}
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil, errors.New("no counts provided")
	}
	return out, nil
}

func stressGridSize(playerCount int) (int, int) {
	side := 1
	for side*side < playerCount {
		side++
	}
	return side, side
}

func generateStressSpawns(playerCount int, width int) []tilePos {
	out := make([]tilePos, 0, playerCount)
	for i := 0; i < playerCount; i++ {
		out = append(out, tilePos{
			X: i % width,
			Y: i / width,
		})
	}
	return out
}

func dialWSClientWithError(host, playerID string, spawn tilePos) (*websocket.Conn, error) {
	conn, _, err := websocket.DefaultDialer.Dial(
		fmt.Sprintf("ws://%s/ws?playerId=%s&spawnX=%d&spawnY=%d", host, playerID, spawn.X, spawn.Y),
		nil,
	)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func waitForPlayerAddedWithError(conn *websocket.Conn, playerID string, spawn tilePos, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)

	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for player_added")
		}

		msg, err := readServerMessage(conn, boundedReadTimeout(time.Until(deadline)))
		if err != nil {
			if isTimeoutError(err) {
				continue
			}
			return err
		}

		switch msg.Type {
		case "connected":
			continue
		case "player_added":
			if msg.PlayerID != playerID {
				return fmt.Errorf("player id mismatch: got %q want %q", msg.PlayerID, playerID)
			}
			if msg.Player == nil {
				return errors.New("missing player payload")
			}
			if msg.Player.Tile != spawn {
				return fmt.Errorf("spawn mismatch: got %+v want %+v", msg.Player.Tile, spawn)
			}
			return nil
		case "error":
			return fmt.Errorf("server error: %s", msg.Error)
		default:
			continue
		}
	}
}

func waitForWorldTickWithPlayerCount(conn *websocket.Conn, expectedPlayers int, timeout time.Duration) (wsSnapshot, error) {
	deadline := time.Now().Add(timeout)
	var lastSnapshot wsSnapshot

	for {
		if time.Now().After(deadline) {
			return wsSnapshot{}, fmt.Errorf("timed out waiting for world_tick with %d players; lastPlayers=%d", expectedPlayers, len(lastSnapshot.Players))
		}

		msg, err := readServerMessage(conn, boundedReadTimeout(time.Until(deadline)))
		if err != nil {
			if isTimeoutError(err) {
				continue
			}
			return wsSnapshot{}, err
		}
		if msg.Type == "error" {
			return wsSnapshot{}, fmt.Errorf("server error: %s", msg.Error)
		}
		if msg.Type != "world_tick" || msg.Snapshot == nil {
			continue
		}

		lastSnapshot = *msg.Snapshot
		if len(msg.Snapshot.Players) == expectedPlayers {
			return *msg.Snapshot, nil
		}
	}
}

func hasDuplicatePlayers(players []wsServerPlayerState) bool {
	seen := make(map[string]struct{}, len(players))
	for _, p := range players {
		if _, ok := seen[p.ID]; ok {
			return true
		}
		seen[p.ID] = struct{}{}
	}
	return false
}
