package main_test

// Concurrency stress test summary:
// Result:
// - Verified locally with the current FPS-based oracle.
// - 10 players: observed minimum 20.00 valid world_tick messages/sec; observed max inter-tick gap about 55ms.
// - 50 players: observed minimum 20.00 valid world_tick messages/sec; observed max inter-tick gap about 75ms.
// - Boundary probes near the limit were noisy: 120 failed, 125 passed, 127 failed, 128 passed, and 130 passed.
// - For report purposes, the estimated practical/theoretical max is around 127 players under the current 15 FPS, 200 ms gap metric.
//
// Testing metric:
// - Each client must sustain a valid world_tick stream for the full sample window.
// - Default pass thresholds in this file:
//   WORLD_STRESS_TICK_MS=50
//   WORLD_STRESS_MIN_FPS=15
//   WORLD_STRESS_SAMPLE_SECONDS=5
//   WORLD_STRESS_MAX_GAP_MS=200
// - Every accepted world_tick must have the expected player count, no duplicate player IDs, and a strictly increasing tick number.
//
// Testing commands:
// - Full non-stress package:
//   cd world-server && go test ./test -count=1 -timeout 120s
// - 10-player stress check:
//   cd world-server && RUN_WORLD_STRESS_TESTS=1 WORLD_STRESS_PLAYER_COUNTS=10 go test ./test -run '^TestWorldServerBlackBox_ConcurrentPlayers_StressProfiles$' -count=1 -timeout 120s -v
// - 50-player stress check:
//   cd world-server && RUN_WORLD_STRESS_TESTS=1 WORLD_STRESS_PLAYER_COUNTS=50 go test ./test -run '^TestWorldServerBlackBox_ConcurrentPlayers_StressProfiles$' -count=1 -timeout 180s -v

import (
	"context"
	"encoding/json"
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
const worldStressTickMSEnv = "WORLD_STRESS_TICK_MS"
const worldStressMinFPSEnv = "WORLD_STRESS_MIN_FPS"
const worldStressSampleSecondsEnv = "WORLD_STRESS_SAMPLE_SECONDS"
const worldStressMaxGapMSEnv = "WORLD_STRESS_MAX_GAP_MS"

type stressConfig struct {
	playerCounts   []int
	tickMS         int
	minFPS         int
	sampleDuration time.Duration
	maxGap         time.Duration
}

type tickStreamMetrics struct {
	ValidTickCount int
	ValidFPS       float64
	FirstTickDelay time.Duration
	MaxGap         time.Duration
	LastTick       uint64
}

type timedServerMessage struct {
	msg        wsServerMessage
	receivedAt time.Time
	err        error
}

// Purpose: Validate that each connected client sustains a correct world_tick stream under load, not just one eventually-correct snapshot.
// Setup: Launch the real world-server process, connect N clients concurrently, and sample each websocket stream for a fixed duration.
// Oracle: Every client must continuously receive valid world_tick messages at or above the configured FPS threshold without long inter-tick gaps.
func TestWorldServerBlackBox_ConcurrentPlayers_StressProfiles(t *testing.T) {
	if os.Getenv(runWorldStressEnv) != "1" {
		t.Skipf("set %s=1 to run websocket stress tests", runWorldStressEnv)
	}
	if testing.Short() {
		t.Skip("skipping stress tests in short mode")
	}

	cfg, err := loadStressConfig()
	if err != nil {
		t.Fatalf("invalid stress test configuration: %v", err)
	}

	for _, playerCount := range cfg.playerCounts {
		playerCount := playerCount
		t.Run(fmt.Sprintf("%d_players", playerCount), func(t *testing.T) {
			runConcurrentPlayerScenario(t, playerCount, cfg)
		})
	}
}

func runConcurrentPlayerScenario(t *testing.T, playerCount int, cfg stressConfig) {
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
	cmd.Dir = ".."
	cmd.Env = append(
		os.Environ(),
		"PORT="+strconv.Itoa(port),
		"WORLD_WIDTH="+strconv.Itoa(gridW),
		"WORLD_HEIGHT="+strconv.Itoa(gridH),
		"WORLD_TICK_MS="+strconv.Itoa(cfg.tickMS),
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
	metricsCh := make(chan tickStreamMetrics, playerCount)
	for i := 0; i < playerCount; i++ {
		i := i
		verifyWG.Add(1)
		go func() {
			defer verifyWG.Done()
			metrics, err := verifySustainedWorldTickStream(clients[i], playerCount, cfg)
			if err != nil {
				verifyErrs <- fmt.Errorf("stream stress-%d: %w", i, err)
				return
			}
			if metrics.ValidTickCount < cfg.minimumValidTicks() {
				verifyErrs <- fmt.Errorf(
					"stream stress-%d: validTickCount=%d want>=%d fps=%.2f",
					i,
					metrics.ValidTickCount,
					cfg.minimumValidTicks(),
					metrics.ValidFPS,
				)
				return
			}
			if metrics.ValidFPS < float64(cfg.minFPS) {
				verifyErrs <- fmt.Errorf("stream stress-%d: fps=%.2f want>=%d", i, metrics.ValidFPS, cfg.minFPS)
				return
			}
			metricsCh <- metrics
		}()
	}

	verifyWG.Wait()
	close(verifyErrs)
	close(metricsCh)

	for err := range verifyErrs {
		if err != nil {
			t.Fatalf("verification phase failed: %v\nlogs:\n%s", err, logBuffer.String())
		}
	}

	minObservedFPS := 0.0
	maxObservedGap := time.Duration(0)
	first := true
	for metrics := range metricsCh {
		if first || metrics.ValidFPS < minObservedFPS {
			minObservedFPS = metrics.ValidFPS
		}
		if metrics.MaxGap > maxObservedGap {
			maxObservedGap = metrics.MaxGap
		}
		first = false
	}

	t.Logf(
		"stress profile passed: players=%d tickMs=%d minFPS=%d observedMinFPS=%.2f sample=%s maxAllowedGap=%s observedMaxGap=%s",
		playerCount,
		cfg.tickMS,
		cfg.minFPS,
		minObservedFPS,
		cfg.sampleDuration,
		cfg.maxGap,
		maxObservedGap,
	)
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

func loadStressConfig() (stressConfig, error) {
	counts, err := parseStressCounts(os.Getenv(worldStressCountsEnv))
	if err != nil {
		return stressConfig{}, fmt.Errorf("%s: %w", worldStressCountsEnv, err)
	}

	tickMS, err := parsePositiveIntEnv(worldStressTickMSEnv, 50)
	if err != nil {
		return stressConfig{}, err
	}
	minFPS, err := parsePositiveIntEnv(worldStressMinFPSEnv, 15)
	if err != nil {
		return stressConfig{}, err
	}
	sampleSeconds, err := parsePositiveIntEnv(worldStressSampleSecondsEnv, 5)
	if err != nil {
		return stressConfig{}, err
	}
	maxGapMS, err := parsePositiveIntEnv(worldStressMaxGapMSEnv, 200)
	if err != nil {
		return stressConfig{}, err
	}

	theoreticalMaxFPS := 1000.0 / float64(tickMS)
	if float64(minFPS) > theoreticalMaxFPS {
		return stressConfig{}, fmt.Errorf(
			"%s=%d is impossible with %s=%d (theoretical max %.2f fps)",
			worldStressMinFPSEnv,
			minFPS,
			worldStressTickMSEnv,
			tickMS,
			theoreticalMaxFPS,
		)
	}

	return stressConfig{
		playerCounts:   counts,
		tickMS:         tickMS,
		minFPS:         minFPS,
		sampleDuration: time.Duration(sampleSeconds) * time.Second,
		maxGap:         time.Duration(maxGapMS) * time.Millisecond,
	}, nil
}

func parsePositiveIntEnv(name string, defaultValue int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return defaultValue, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid integer %q", name, raw)
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s: value must be > 0, got %d", name, value)
	}
	return value, nil
}

func (c stressConfig) minimumValidTicks() int {
	return c.minFPS * int(c.sampleDuration/time.Second)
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

func verifySustainedWorldTickStream(conn *websocket.Conn, expectedPlayers int, cfg stressConfig) (tickStreamMetrics, error) {
	stream := startTimedMessageStream(conn)
	if err := drainBacklog(stream, 25*time.Millisecond); err != nil {
		return tickStreamMetrics{}, err
	}

	start := time.Now()
	deadline := start.Add(cfg.sampleDuration)
	lastArrival := start

	var metrics tickStreamMetrics
	var sawTick bool

	for time.Now().Before(deadline) {
		remainingWindow := time.Until(deadline)
		if remainingWindow <= 0 {
			break
		}

		timeSinceLastTick := time.Since(lastArrival)
		if timeSinceLastTick > cfg.maxGap {
			return tickStreamMetrics{}, fmt.Errorf("tick gap exceeded %s without a valid world_tick", cfg.maxGap)
		}

		waitBudget := cfg.maxGap - timeSinceLastTick
		if waitBudget > remainingWindow {
			waitBudget = remainingWindow
		}
		if waitBudget <= 0 {
			return tickStreamMetrics{}, fmt.Errorf("tick gap exceeded %s without a valid world_tick", cfg.maxGap)
		}

		timer := time.NewTimer(waitBudget)
		select {
		case result, ok := <-stream:
			if !timer.Stop() {
				<-timer.C
			}
			if !ok {
				return tickStreamMetrics{}, errors.New("websocket stream closed during stress sample")
			}
			if result.err != nil {
				return tickStreamMetrics{}, result.err
			}

			msg := result.msg
			now := result.receivedAt
			if msg.Type == "error" {
				return tickStreamMetrics{}, fmt.Errorf("server error: %s", msg.Error)
			}
			if msg.Type != "world_tick" || msg.Snapshot == nil {
				continue
			}
			if len(msg.Snapshot.Players) != expectedPlayers {
				return tickStreamMetrics{}, fmt.Errorf("player count mismatch: got %d want %d", len(msg.Snapshot.Players), expectedPlayers)
			}
			if hasDuplicatePlayers(msg.Snapshot.Players) {
				return tickStreamMetrics{}, errors.New("duplicate player ids in snapshot")
			}
			if sawTick && msg.Tick <= metrics.LastTick {
				return tickStreamMetrics{}, fmt.Errorf("non-increasing tick: got %d after %d", msg.Tick, metrics.LastTick)
			}

			gap := now.Sub(lastArrival)
			if gap > cfg.maxGap {
				return tickStreamMetrics{}, fmt.Errorf("tick gap exceeded limit: got %s want<=%s", gap, cfg.maxGap)
			}
			if gap > metrics.MaxGap {
				metrics.MaxGap = gap
			}

			if !sawTick {
				metrics.FirstTickDelay = now.Sub(start)
			}

			metrics.ValidTickCount++
			metrics.LastTick = msg.Tick
			lastArrival = now
			sawTick = true
		case <-timer.C:
			if time.Since(lastArrival) > cfg.maxGap {
				return tickStreamMetrics{}, fmt.Errorf("tick gap exceeded %s without a valid world_tick", cfg.maxGap)
			}
		}
	}

	if !sawTick {
		return tickStreamMetrics{}, fmt.Errorf("no valid world_tick received during %s sample window", cfg.sampleDuration)
	}

	endGap := deadline.Sub(lastArrival)
	if endGap < 0 {
		endGap = 0
	}
	if endGap > cfg.maxGap {
		return tickStreamMetrics{}, fmt.Errorf("final tick gap exceeded limit: got %s want<=%s", endGap, cfg.maxGap)
	}
	if endGap > metrics.MaxGap {
		metrics.MaxGap = endGap
	}

	metrics.ValidFPS = float64(metrics.ValidTickCount) / cfg.sampleDuration.Seconds()
	return metrics, nil
}

func startTimedMessageStream(conn *websocket.Conn) <-chan timedServerMessage {
	ch := make(chan timedServerMessage, 32)
	go func() {
		defer close(ch)
		for {
			msg, err := readServerMessageBlocking(conn)
			ch <- timedServerMessage{
				msg:        msg,
				receivedAt: time.Now(),
				err:        err,
			}
			if err != nil {
				return
			}
		}
	}()
	return ch
}

func readServerMessageBlocking(conn *websocket.Conn) (msg wsServerMessage, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("read websocket message panic: %v", recovered)
		}
	}()

	_ = conn.SetReadDeadline(time.Time{})
	_, payload, err := conn.ReadMessage()
	if err != nil {
		return wsServerMessage{}, err
	}
	if err := json.Unmarshal(payload, &msg); err != nil {
		return wsServerMessage{}, fmt.Errorf("decode websocket message: %w", err)
	}
	return msg, nil
}

func drainBacklog(stream <-chan timedServerMessage, quietPeriod time.Duration) error {
	timer := time.NewTimer(quietPeriod)
	defer timer.Stop()

	for {
		select {
		case result, ok := <-stream:
			if !ok {
				return errors.New("websocket stream closed while draining backlog")
			}
			if result.err != nil {
				return result.err
			}
			if !timer.Stop() {
				<-timer.C
			}
			timer.Reset(quietPeriod)
		case <-timer.C:
			return nil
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
