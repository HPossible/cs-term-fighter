package main

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
	"time"

	gamemap "cs-term-fighter/backend/map"
)

// Test organization for TAs:
// 1. Wild encounter seeding and spawn safety.
// 2. Movement blocking against live encounter tiles.
// 3. Player registration behavior when encounters occupy candidate spawn tiles.

// Purpose: Verify that enabling wild encounters seeds the hub with live map encounters immediately.
// Setup: Create a walkable world, inject deterministic RNG, and configure one allowed species.
// Inputs: Construct a hub with maxWildPokemon enabled.
// Oracle: The hub seeds the minimum active encounter count, every encounter is unique, every tile is walkable, and every level stays within 1..4.
func TestWorldHub_SeedsWildPokemonUpToCap(t *testing.T) {
	wildPokemonSeq.Store(0)

	world, err := gamemap.NewAuthoritativeWorld("wild-cap", 4, 4, 1, true, gamemap.AuthoritativeWorldConfig{})
	if err != nil {
		t.Fatalf("create world: %v", err)
	}

	hub := newWorldHubWithConfig("wild-cap", world, buildWSMapState(world.Grid()), 100*time.Millisecond, worldHubConfig{
		maxWildPokemon: 5,
		wildSpecies:    []string{"Pikachu"},
		rng:            rand.New(rand.NewSource(1)),
		now:            func() time.Time { return time.Unix(1, 0).UTC() },
	})

	pokemons := hub.snapshotWildPokemons()
	if len(pokemons) != minimumWildPokemonActive {
		t.Fatalf("expected %d wild pokemon, got %d", minimumWildPokemonActive, len(pokemons))
	}

	seenTiles := make(map[gamemap.TilePos]struct{}, len(pokemons))
	for _, pokemon := range pokemons {
		if pokemon.Species != "Pikachu" {
			t.Fatalf("unexpected species %q", pokemon.Species)
		}
		if pokemon.Level < 1 || pokemon.Level > 4 {
			t.Fatalf("pokemon level out of range: %d", pokemon.Level)
		}
		if !world.Grid().IsWalkable(pokemon.Tile) {
			t.Fatalf("pokemon spawned on non-walkable tile: %+v", pokemon.Tile)
		}
		if _, exists := seenTiles[pokemon.Tile]; exists {
			t.Fatalf("duplicate pokemon tile: %+v", pokemon.Tile)
		}
		seenTiles[pokemon.Tile] = struct{}{}
	}
}

// Purpose: Verify that player input is suppressed when it would move onto a live wild encounter tile.
// Setup: Create a 3x1 walkable world with one player at (0,0) and one wild encounter at (1,0).
// Inputs: Hold right input for one tick.
// Oracle: The player remains in place, the encounter remains active, and the held input is restored after the tick.
func TestWorldHub_BlocksMoveIntoWildPokemonTile(t *testing.T) {
	wildPokemonSeq.Store(0)

	world, err := gamemap.NewAuthoritativeWorld("wild-capture", 3, 1, 1, true, gamemap.AuthoritativeWorldConfig{})
	if err != nil {
		t.Fatalf("create world: %v", err)
	}

	hub := newWorldHubWithConfig("wild-capture", world, buildWSMapState(world.Grid()), 100*time.Millisecond, worldHubConfig{
		maxWildPokemon: 0,
		rng:            rand.New(rand.NewSource(7)),
	})

	hub.wildPokemons = map[string]wsWildPokemon{
		"wild-fixed": {
			ID:      "wild-fixed",
			Species: "Pikachu",
			Tile:    gamemap.TilePos{X: 1, Y: 0},
		},
	}
	hub.wildRespawnDue = nil

	if _, err := world.AddPlayerAtTile("player-1", gamemap.TilePos{X: 0, Y: 0}); err != nil {
		t.Fatalf("add player: %v", err)
	}

	if err := world.SetPlayerInput("player-1", gamemap.InRight); err != nil {
		t.Fatalf("set input: %v", err)
	}
	res := hub.tickWorldLocked()

	if len(res.Updates) != 1 {
		t.Fatalf("expected one player update, got %d", len(res.Updates))
	}
	update := res.Updates[0]
	if update.Tile != (gamemap.TilePos{X: 0, Y: 0}) {
		t.Fatalf("expected blocked player to remain at spawn, got %+v", update.Tile)
	}
	if update.EnteredNewTile {
		t.Fatal("expected move into pokemon tile to be blocked")
	}
	if len(hub.wildPokemons) != 1 {
		t.Fatalf("expected pokemon to remain on map, active=%d", len(hub.wildPokemons))
	}

	player, ok := world.GetPlayer("player-1")
	if !ok {
		t.Fatal("expected player to remain registered")
	}
	if player.Tile != (gamemap.TilePos{X: 0, Y: 0}) {
		t.Fatalf("expected player tile to stay unchanged, got %+v", player.Tile)
	}
	if player.Input != gamemap.InRight {
		t.Fatalf("expected held input to be restored after blocked tick, got %d", player.Input)
	}
}

// Purpose: Verify that deterministic registration rejects an explicit spawn tile already occupied by a wild encounter.
// Setup: Create a 2x1 world with one live encounter at (1,0) and one buffered fake client.
// Inputs: Call handleRegister with spawn tile (1,0).
// Oracle: The client receives an error message and no player is inserted into world state.
func TestWorldHub_HandleRegisterRejectsWildPokemonSpawnTile(t *testing.T) {
	world, err := gamemap.NewAuthoritativeWorld("wild-register-fixed", 2, 1, 1, true, gamemap.AuthoritativeWorldConfig{})
	if err != nil {
		t.Fatalf("create world: %v", err)
	}

	hub := newWorldHubWithConfig("wild-register-fixed", world, buildWSMapState(world.Grid()), 100*time.Millisecond, worldHubConfig{
		maxWildPokemon: 0,
		rng:            rand.New(rand.NewSource(11)),
	})
	hub.wildPokemons = map[string]wsWildPokemon{
		"wild-fixed": {
			ID:      "wild-fixed",
			Species: "Pikachu",
			Tile:    gamemap.TilePos{X: 1, Y: 0},
		},
	}

	client := &wsClient{send: make(chan []byte, 1)}
	spawn := gamemap.TilePos{X: 1, Y: 0}

	hub.handleRegister(registerCommand{
		client:      client,
		requestedID: "player-1",
		tile:        &spawn,
	})

	select {
	case payload := <-client.send:
		var msg wsServerMessage
		if err := json.Unmarshal(payload, &msg); err != nil {
			t.Fatalf("decode server message: %v", err)
		}
		if msg.Type != "error" {
			t.Fatalf("expected error response, got %q", msg.Type)
		}
		if !strings.Contains(msg.Error, "spawn tile occupied by pokemon") {
			t.Fatalf("unexpected error message: %q", msg.Error)
		}
	default:
		t.Fatal("expected error message for blocked spawn tile")
	}

	if client.playerID != "" {
		t.Fatalf("client should not receive a player ID, got %q", client.playerID)
	}
	if _, ok := world.GetPlayer("player-1"); ok {
		t.Fatal("player should not be added on top of a pokemon tile")
	}
}

// Purpose: Verify that random registration excludes tiles currently occupied by wild encounters.
// Setup: Create a 3x1 world with one live encounter at the center tile and one buffered fake client.
// Inputs: Call handleRegister without an explicit spawn tile.
// Oracle: The client is added successfully and the chosen tile is not the encounter tile.
func TestWorldHub_HandleRegisterRandomSpawnAvoidsWildPokemonTile(t *testing.T) {
	world, err := gamemap.NewAuthoritativeWorld("wild-register-random", 3, 1, 1, true, gamemap.AuthoritativeWorldConfig{})
	if err != nil {
		t.Fatalf("create world: %v", err)
	}

	hub := newWorldHubWithConfig("wild-register-random", world, buildWSMapState(world.Grid()), 100*time.Millisecond, worldHubConfig{
		maxWildPokemon: 0,
		rng:            rand.New(rand.NewSource(13)),
	})
	hub.wildPokemons = map[string]wsWildPokemon{
		"wild-fixed": {
			ID:      "wild-fixed",
			Species: "Pikachu",
			Tile:    gamemap.TilePos{X: 1, Y: 0},
		},
	}

	client := &wsClient{send: make(chan []byte, 1)}

	hub.handleRegister(registerCommand{
		client:      client,
		requestedID: "player-1",
	})

	select {
	case payload := <-client.send:
		var msg wsServerMessage
		if err := json.Unmarshal(payload, &msg); err != nil {
			t.Fatalf("decode server message: %v", err)
		}
		if msg.Type != "player_added" {
			t.Fatalf("expected player_added response, got %q", msg.Type)
		}
		if msg.Player == nil {
			t.Fatal("expected player payload for random spawn")
		}
		if msg.Player.Tile == (gamemap.TilePos{X: 1, Y: 0}) {
			t.Fatalf("random spawn landed on pokemon tile: %+v", msg.Player.Tile)
		}
	default:
		t.Fatal("expected player_added message for random spawn")
	}

	player, ok := world.GetPlayer("player-1")
	if !ok {
		t.Fatal("expected player to be added for random spawn")
	}
	if player.Tile == (gamemap.TilePos{X: 1, Y: 0}) {
		t.Fatalf("registered player landed on pokemon tile: %+v", player.Tile)
	}
}
