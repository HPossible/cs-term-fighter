  World-Server and Map: Test Scenarios and Test Cases

  Scope

  This section documents testing for the world-server and map subsystem only. It covers map parsing, authoritative movement, player spawning, world ticks, wild encounter handling, PvP invite signaling, and WebSocket integration.

  Testing Strategy

  We organized the tests in three layers so the structure and intent are easy to assess:

  - Unit tests validate isolated logic in `backend/map`, such as ASCII map parsing, walkability, encounter template loading, and deterministic world simulation.
  - Service-level tests validate the `world-server` hub logic in memory, including wild encounter management and PvP invite handling.
  - Integration tests validate the live WebSocket protocol, first with an in-process server and then with a spawned `go run .` process.

  Main Test Suites

  1. Map parsing and terrain tests
  File:
  https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/backend/map/tile_test.go

  Purpose:
  - Verify that ASCII map files are parsed correctly into tile kinds and walkability.
  - Verify map validation failures for malformed input.

  Setup and teardown:
  - Each test uses in-memory ASCII rows or a temporary file created under `t.TempDir()`.
  - Teardown is automatic through Go's temporary directory cleanup.

  Representative test cases:
  - `TestNewStationaryMap_FromASCIIFile`
    Input: a valid `map.txt` style file with `S`, `#`, `~`, `G`, `H`, and `D`.
    Expected result: the map dimensions are correct, tile kinds are correct, and walkability matches the terrain.
  - `TestBuildStationaryMapFromASCII_ValidationErrors`
    Input: empty rows, inconsistent widths, unsupported characters, and invalid tile size.
    Expected result: each malformed input returns an error.
  - `TestBuildStationaryMapFromASCII_SpawnMarkerActsAsPathTile`
    Input: a map containing `S`.
    Expected result: `S` is treated as a normal walkable path tile.

  2. Encounter template loading tests
  File:
  https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/backend/map/encounters_test.go

  Purpose:
  - Verify parsing of `assets/encounters.txt`.
  - Verify that callers receive copies instead of mutable internal encounter state.

  Setup and teardown:
  - Tests use temporary encounter files and an in-memory `DynamicMap`.

  Representative test cases:
  - `TestLoadEncounterTemplatesFromFile`
    Input: a temporary file with two encounter lines and pipe-delimited moves.
    Expected result: both templates load with the expected name, level, HP, power, and moves.
  - `TestDynamicMap_EncountersReturnsCopy`
    Input: a returned encounter slice is mutated by the test.
    Expected result: the internal `DynamicMap` encounter data is unchanged.

  3. Authoritative world simulation tests
  File:
  https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/backend/map/world_test.go

  Purpose:
  - Validate the core authoritative movement engine.
  - Validate occupancy, player lifecycle, spawn rules, and tick determinism.

  Setup and teardown:
  - Tests construct small ASCII worlds with helper functions.
  - No external services are required.

  Representative test cases:
  - `TestAuthoritativeWorld_TickUpdatesPlayers`
    Input: one player at `(0,0)` with `InRight`, then `Tick(0.7)`.
    Expected result: the player moves to `(1,0)`, the tick increments, and the snapshot occupancy matches.
  - `TestAuthoritativeWorld_DiscreteMovement_OneTilePerTick`
    Input: `Tick(5.0)` with a held right input.
    Expected result: the player still moves only one tile.
  - `TestAuthoritativeWorld_BlocksMoveIntoOccupiedTile`
    Input: two players moving into the same contested space.
    Expected result: collision resolution prevents illegal overlap and preserves a valid occupancy map.
  - `TestAuthoritativeWorld_ConcurrentFivePlayers_NextTickMatchesExpectedMap`
    Input: five concurrent `SetPlayerInput` calls followed by one tick.
    Expected result: the next snapshot matches the exact expected map layout.
  - `TestAuthoritativeWorld_AddPlayerAtTile_ValidationAndPlacement`
    Input: valid spawn tile, wall tile, out-of-bounds tile, occupied tile.
    Expected result: valid placement succeeds and invalid placements return explicit errors.

  4. Wild encounter hub tests
  File:
  https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/world-server/main_wild_pokemon_test.go

  Purpose:
  - Validate live wild encounter management inside the world hub.

  Setup and teardown:
  - Tests build an in-memory `AuthoritativeWorld` and `worldHub`.
  - Seeded RNG and injected clocks are used where deterministic behavior matters.

  Representative test cases:
  - `TestWorldHub_SeedsWildPokemonUpToCap`
    Input: a new hub with wild encounters enabled.
    Expected result: the hub seeds live wild encounters on unique walkable tiles, each with level `1..4`.
  - `TestWorldHub_BlocksMoveIntoWildPokemonTile`
    Input: a player attempts to move into a tile occupied by a wild encounter.
    Expected result: the player stays in place and the encounter remains active.
  - `TestWorldHub_HandleRegisterRejectsWildPokemonSpawnTile`
    Input: a deterministic spawn request onto a wild encounter tile.
    Expected result: registration fails with an error.
  - `TestWorldHub_HandleRegisterRandomSpawnAvoidsWildPokemonTile`
    Input: a random spawn request when one tile is occupied by a wild encounter.
    Expected result: the player is added on a different legal tile.

  5. PvP invite hub tests
  File:
  https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/world-server/main_battle_invite_test.go

  Purpose:
  - Validate local invite rules before the backend battle API is called.

  Setup and teardown:
  - Tests use an in-memory world, fake WebSocket clients, and a fake `battleCreator`.
  - Time is injected so invite expiration can be tested deterministically.

  Representative test cases:
  - `TestWorldHub_BattleInviteRequestSuccess`
    Input: a valid invite from player A to nearby player B.
    Expected result: A receives `battle_invite_pending` and B receives `battle_invite_received`.
  - `TestWorldHub_BattleInviteRejectNotifiesInviter`
    Input: B rejects a pending invite.
    Expected result: A receives `battle_invite_rejected` and the invite is cleaned up.
  - `TestWorldHub_BattleInviteAcceptCreatesBattleAndNotifiesBoth`
    Input: B accepts and both sides provide selected term IDs.
    Expected result: the fake battle creator is called once with the correct IDs and both clients receive `battle_invite_accepted`.
  - `TestWorldHub_BattleInviteExpiryAndLateAccept`
    Input: time is advanced beyond the TTL and B accepts late.
    Expected result: both sides receive `battle_invite_expired` and the late response fails.
  - `TestWorldHub_BattleInviteValidationFailures`
    Input: self invite, disconnected target, out-of-range target, duplicate pending invite.
    Expected result: each invalid request returns `battle_invite_failed`.

  6. In-process WebSocket integration test
  File:
  https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/world-server/test/world_test.go

  Purpose:
  - Validate end-to-end world-server behavior through a live WebSocket handler without spawning a separate process.

  Setup and teardown:
  - The test starts `worldHub.run` in a goroutine.
  - It exposes `/ws` using `httptest.NewServer`.
  - Three real WebSocket clients connect with deterministic spawn coordinates.
  - Teardown closes sockets and cancels the server context.

  Representative test case:
  - `TestWorldServer_WS_ThreeClientsFixedSpawn_MoveDown_SameSnapshot`
    Input: three clients spawn at `(0,1)`, `(0,2)`, and `(0,3)` and all send downward input.
    Expected result: every client receives the same authoritative `world_tick` snapshot at the same tick, proving consistent multiplayer state propagation.

  7. Black-box world-server process test
  File:
  https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/world-server/test/blackbox_ws_test.go

  Purpose:
  - Validate the behavior of the actual executable, not just in-memory test wiring.

  Setup and teardown:
  - The test reserves a TCP port and starts `go run .` as a subprocess.
  - It waits for `GET /health` to return `200`.
  - Three WebSocket clients then connect to the real process.
  - Teardown cancels the process and waits for exit.

  Representative test case:
  - `TestWorldServerBlackBox_ThreeClientsFixedSpawn_MoveDown_SameSnapshot`
    Input: the same three-client movement scenario as the in-process integration test.
    Expected result: all clients observe the same snapshot and tick, showing that the built server behaves correctly in a realistic runtime environment.

  Edge Cases, Boundary Conditions, and Error Handling

  The test design intentionally covers:

  - malformed ASCII map input,
  - invalid tile sizes,
  - out-of-bounds coordinates,
  - unsupported terrain symbols,
  - duplicate player IDs,
  - missing players,
  - blocked movement into walls,
  - blocked movement into occupied tiles,
  - negative delta time,
  - no free spawn tile,
  - no walkable tile at all,
  - spawning onto a wild encounter tile,
  - invite rejection,
  - invite expiration,
  - out-of-range PvP invites,
  - duplicate pending invites,
  - real-process startup and WebSocket readiness.

  Brief Guideline for TAs

  To understand how the tests are organized:
  - Start with `backend/map/tile_test.go` and `backend/map/encounters_test.go` for the smallest unit tests.
  - Then read `backend/map/world_test.go` for the authoritative simulation logic.
  - Then read `world-server/main_wild_pokemon_test.go` and `world-server/main_battle_invite_test.go` for world hub behavior.
  - Finally read `world-server/test/world_test.go` and `world-server/test/blackbox_ws_test.go` for integration coverage.

  To understand what aspects of the system they validate:
  - Unit tests validate parsing, walkability, encounter loading, and deterministic movement logic.
  - Service tests validate wild encounter rules and PvP invite rules.
  - Integration tests validate the actual WebSocket protocol and snapshot consistency across multiple clients.

  To install and run the tests:
  - Install Go `1.25.x`.
  - From the repository root, run:
    `go test ./backend/map -count=1`
  - From `world-server/`, run:
    `go test . -count=1`
  - For the black-box process test, run:
    `cd world-server && go test ./test -run TestWorldServerBlackBox_ThreeClientsFixedSpawn_MoveDown_SameSnapshot -count=1 -timeout 90s -v`

  Relevant Testing Infrastructure

  - Map parser tests:
    https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/backend/map/tile_test.go
  - Encounter loader tests:
    https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/backend/map/encounters_test.go
  - Authoritative world tests:
    https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/backend/map/world_test.go
  - Wild encounter hub tests:
    https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/world-server/main_wild_pokemon_test.go
  - PvP invite hub tests:
    https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/world-server/main_battle_invite_test.go
  - In-process WebSocket integration:
    https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/world-server/test/world_test.go
  - Black-box WebSocket integration:
    https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/world-server/test/blackbox_ws_test.go

  Software Engineering Practices

  This subsystem also shows several software engineering practices that support testing quality:

  - Version control and pull-request workflow: the repository history includes merge commits from GitHub pull requests, for example merge commit `519ed5d` for PR `#23`.
  - Automated CI: GitHub Actions is configured in
    https://github.com/Fuyi-Yang/cs-term-fighter/blob/d98cf068da537889968eaa0a79b056cc9638c143/.github/workflows/ci.yml
    The CI pipeline runs `backend/map` tests and a world-server black-box WebSocket test.
  - Layered testing: the project uses unit, service, integration, and black-box tests rather than relying on only one style of validation.

