package main

import (
	"math/rand"
	"testing"
	"time"

	gamemap "cs-term-fighter/backend/map"
)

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
	if len(pokemons) != 5 {
		t.Fatalf("expected 5 wild pokemon, got %d", len(pokemons))
	}

	seenTiles := make(map[gamemap.TilePos]struct{}, len(pokemons))
	for _, pokemon := range pokemons {
		if pokemon.Species != "Pikachu" {
			t.Fatalf("unexpected species %q", pokemon.Species)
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

func TestWorldHub_WildCaptureSchedulesRespawn(t *testing.T) {
	wildPokemonSeq.Store(0)

	world, err := gamemap.NewAuthoritativeWorld("wild-capture", 3, 1, 1, true, gamemap.AuthoritativeWorldConfig{})
	if err != nil {
		t.Fatalf("create world: %v", err)
	}

	fixedNow := time.Date(2026, time.January, 2, 15, 4, 5, 0, time.UTC)

	hub := newWorldHubWithConfig("wild-capture", world, buildWSMapState(world.Grid()), 100*time.Millisecond, worldHubConfig{
		maxWildPokemon: 1,
		wildSpecies:    []string{"Pikachu"},
		wildRespawnMin: 45 * time.Second,
		wildRespawnMax: 45 * time.Second,
		rng:            rand.New(rand.NewSource(7)),
		now:            func() time.Time { return fixedNow },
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
	res := world.Tick(0.1)

	hub.handleWildPokemonEncounters(res.Updates, fixedNow)

	if len(hub.wildPokemons) != 0 {
		t.Fatalf("expected captured pokemon to be removed, active=%d", len(hub.wildPokemons))
	}
	if len(hub.wildRespawnDue) != 1 {
		t.Fatalf("expected one scheduled respawn, got %d", len(hub.wildRespawnDue))
	}
	wantDue := fixedNow.Add(45 * time.Second)
	if !hub.wildRespawnDue[0].Equal(wantDue) {
		t.Fatalf("unexpected respawn due time: got %s want %s", hub.wildRespawnDue[0], wantDue)
	}

	hub.processDueWildRespawns(res.Snapshot, fixedNow.Add(44*time.Second))
	if len(hub.wildPokemons) != 0 {
		t.Fatalf("wild pokemon should not respawn before due time")
	}

	hub.processDueWildRespawns(res.Snapshot, fixedNow.Add(45*time.Second))
	if len(hub.wildPokemons) != 1 {
		t.Fatalf("expected exactly one respawned pokemon, got %d", len(hub.wildPokemons))
	}

	for _, pokemon := range hub.wildPokemons {
		if pokemon.Tile == (gamemap.TilePos{X: 1, Y: 0}) {
			t.Fatalf("respawned pokemon should not overlap player tile: %+v", pokemon.Tile)
		}
		if !world.Grid().IsWalkable(pokemon.Tile) {
			t.Fatalf("respawned pokemon on non-walkable tile: %+v", pokemon.Tile)
		}
	}
}
