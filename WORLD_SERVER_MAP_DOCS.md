# World-Server and Map Documentation

This document is written specifically for the CS130 final report sections that cover the `world-server/` service and the `backend/map/` subsystem. It is intentionally scoped to the world simulation, map loading, movement, WebSocket protocol, wild encounter spawning, and the tests that validate those behaviors.

## 1. Scope Summary

### What this subsystem does

- `backend/map` provides the core tile-based world model.
- `world-server` exposes the runtime world over HTTP and WebSocket.
- The world server is authoritative for player movement, occupancy, battle invite range checks, and wild encounter placement.
- The frontend renders the server-provided map and snapshot state and sends movement and battle actions back over WebSocket.

### What is implemented now

- ASCII map loading from `assets/map.txt` or another configured map file.
- Tile-based authoritative movement with collision against terrain and occupied tiles.
- Player registration with deterministic spawn support through WebSocket query parameters.
- Periodic world ticks with snapshot broadcasts.
- Runtime wild encounter spawning, lifetime expiry, and respawn scheduling.
- PvP battle invite signaling through the world server.
- Wild battle start notification from frontend to world server so the chosen encounter is removed from the live map.

### Important current-state notes

- Wild encounter spawning is not database-backed. Encounter instances live only in `world-server` memory.
- The world server currently spawns wild encounters on any walkable, unoccupied tile, not only grass tiles.
- The encounter asset file contains authored level, HP, power, and move data, but the current live spawn pipeline only uses encounter names as the species pool.
- The backend contains a `worldclient` that expects `GET /api/encounters/{id}`, but the current world server does not expose that endpoint.
- `WORLD_TEST_ADDPLAYER_TILE` appears in existing docs and `.env.example`, but the current code does not read it. Deterministic spawn in tests is done with the WebSocket query parameters `spawnX` and `spawnY`.

## 2. Architecture Summary

| Component | Location | Responsibility |
| --- | --- | --- |
| Static terrain model | `backend/map/stationary_map.go` | Parses ASCII terrain, stores tile kinds and walkability, computes legal tile movement. |
| Runtime player state | `backend/map/dynamic_map.go` | Stores connected players, occupancy, input state, tick count, and encounter template copies. |
| Authoritative world facade | `backend/map/world.go` | Combines terrain and runtime state behind a concurrency-safe API for ticking, spawning, and querying. |
| Encounter template loader | `backend/map/encounters.go` | Loads named encounter templates from `assets/encounters.txt`. |
| World WebSocket service | `world-server/main.go` | Accepts client connections, registers players, broadcasts snapshots, manages wild encounters, and processes world actions. |
| PvP battle invite bridge | `world-server/battle_invites.go` | Validates local battle invite rules and calls the backend battle API for PvP battle creation. |

### Runtime data flow

1. The world server starts and loads either the configured ASCII map file or a generated open grid.
2. `AuthoritativeWorld` wraps the static map and a fresh `DynamicMap`.
3. The world hub seeds wild encounters if wild spawning is enabled.
4. Clients connect to `GET /ws`, optionally providing `playerId`, `spawnX`, and `spawnY`.
5. Each tick, the world server:
   - applies player inputs through the authoritative world,
   - expires wild encounters whose lifetime ended,
   - removes encounters that were marked as started,
   - processes due respawns,
   - re-fills the minimum wild population,
   - broadcasts a `world_tick` snapshot.

### Persistence boundary

- Static map data comes from files in the repository.
- Runtime player positions and wild encounters are in-memory only.
- Redis is pinged for health visibility, but the current world simulation does not persist its live world state to Redis.
- PostgreSQL is not part of the spawn loop.
- Database writes happen later in the backend battle flow when a completed wild battle grants XP or captures a term.

## 3. Full API Documentation

## 3.1 `backend/map` package

The `backend/map` package is the core API for the world and map domain.

### Core exported types

| Type | Purpose |
| --- | --- |
| `TilePos` | Integer grid coordinate with `X` and `Y`. |
| `InputMask` | Bitmask encoding `InUp`, `InDown`, `InLeft`, `InRight`. |
| `TileKind` | Terrain classification: `TileWall`, `TilePath`, `TileGrass`, `TileWater`, `TileHouseFloor`, `TileDoor`. |
| `StationaryMap` | Immutable-by-convention terrain grid with walkability metadata. |
| `EncounterTemplate` | Named encounter archetype loaded from `assets/encounters.txt`. |
| `PlayerState` | Runtime view of one player in the world. |
| `TileOccupancy` | Snapshot record of which player IDs occupy a tile. |
| `WorldSnapshot` | Read-only copy of authoritative dynamic state. |
| `DynamicStepFn` | Function signature used by `DynamicMap.Tick` to advance one player. |
| `PlayerTickUpdate` | Per-player tick outcome. |
| `TickResult` | Whole-world authoritative tick result. |
| `AuthoritativeWorld` | Thread-safe facade over static terrain and dynamic runtime state. |
| `AuthoritativeWorldConfig` | Configuration object for authoritative world construction. |

### `TileKind`

| API | Signature | Behavior |
| --- | --- | --- |
| `IsWalkable` | `func (k TileKind) IsWalkable() bool` | Returns `false` only for `TileWall`; all other tile kinds are treated as walkable. |

### `StationaryMap` constructors

| API | Signature | Parameters | Returns | Errors / Notes |
| --- | --- | --- | --- | --- |
| `NewStationaryMap` | `func NewStationaryMap(name string, mapFilePath string) (*StationaryMap, error)` | `name`: logical map name. `mapFilePath`: ASCII map file path. | Parsed `StationaryMap`. | Fails on missing file, invalid dimensions, invalid tile size, inconsistent row widths, or unsupported tile characters. |
| `NewStationaryMapFromDimensions` | `func NewStationaryMapFromDimensions(name string, width, height int, tileSize float64, defaultWalkable bool) (*StationaryMap, error)` | Creates a blank map of the requested size. | `StationaryMap` filled with `TilePath` if `defaultWalkable` is true, otherwise `TileWall`. | Fails if width, height, or tile size are non-positive. |
| `BuildStationaryMapFromASCII` | `func BuildStationaryMapFromASCII(name string, rows []string, tileSize float64) (*StationaryMap, error)` | `rows`: ASCII map rows. | `StationaryMap` built directly from row strings. | Fails on empty input, inconsistent row widths, unsupported tile characters, or non-positive tile size. |

### `StationaryMap` methods

| API | Signature | Parameters | Returns | Behavior |
| --- | --- | --- | --- | --- |
| `Clone` | `func (m *StationaryMap) Clone() *StationaryMap` | None. | Deep copy of the map. | Copies tile grid, walkability array, and cached walkable tiles. |
| `InBounds` | `func (m *StationaryMap) InBounds(t TilePos) bool` | `t`: tile coordinate. | `true` if within `[0,W)` and `[0,H)`. | Returns `false` on nil receiver. |
| `IsWalkable` | `func (m *StationaryMap) IsWalkable(t TilePos) bool` | `t`: tile coordinate. | Walkability of tile. | Returns `false` for out-of-bounds tiles. |
| `WalkableTiles` | `func (m *StationaryMap) WalkableTiles() []TilePos` | None. | Copy of cached walkable tile list. | Safe for callers to mutate. |
| `SetWalkable` | `func (m *StationaryMap) SetWalkable(t TilePos, walkable bool)` | `t`: tile coordinate. `walkable`: desired state. | None. | Mutates both the `Walkable` array and tile kind, then rebuilds the walkable cache. Out-of-bounds writes are ignored. |
| `Fill` | `func (m *StationaryMap) Fill(walkable bool)` | `walkable`: desired fill state. | None. | Replaces all tiles with `TilePath` or `TileWall`, then rebuilds the walkable cache. |
| `TileAt` | `func (m *StationaryMap) TileAt(t TilePos) (TileKind, bool)` | `t`: tile coordinate. | Tile kind and in-bounds flag. | Returns `false` when out of bounds. |
| `MoveTile` | `func (m *StationaryMap) MoveTile(from TilePos, input InputMask) (to TilePos, moved bool, hit bool)` | `from`: origin tile. `input`: movement intent. | Destination tile, whether a move occurred, whether terrain blocked movement. | Diagonal or contradictory inputs are collapsed to a single discrete step or rejected. One call moves at most one tile. |

### `EncounterTemplate`

| Field | Type | Meaning |
| --- | --- | --- |
| `Name` | `string` | Display/species name loaded from the encounters asset file. |
| `Level` | `int` | Authored encounter level in the file. |
| `MaxHP` | `int` | Authored HP stat in the file. |
| `Power` | `int` | Authored power stat in the file. |
| `Moves` | `[]string` | Authored move names in the file. |

### `DynamicMap`

Although `DynamicMap` is mostly used internally, it is publicly constructed and therefore part of the package API.

| API | Signature | Parameters | Returns | Behavior |
| --- | --- | --- | --- | --- |
| `NewDynamicMap` | `func NewDynamicMap(now time.Time) *DynamicMap` | `now`: initial timestamp; zero uses `time.Now()`. | Fresh `DynamicMap`. | Loads default encounter templates from `assets/encounters.txt` candidates. |
| `TickCount` | `func (m *DynamicMap) TickCount() uint64` | None. | Current world tick counter. | Counter increments after each `Tick`. |
| `AddPlayer` | `func (m *DynamicMap) AddPlayer(id string, spawn TilePos) (PlayerState, error)` | `id`: player ID. `spawn`: desired tile. | Initial `PlayerState`. | Fails on empty ID, duplicate ID, or occupied tile. |
| `RemovePlayer` | `func (m *DynamicMap) RemovePlayer(id string) bool` | `id`: player ID. | `true` if removed. | Also clears occupancy for that player tile. |
| `SetPlayerInput` | `func (m *DynamicMap) SetPlayerInput(id string, input InputMask) error` | `id`: player ID. `input`: new intent. | None. | Fails if player does not exist. |
| `GetPlayer` | `func (m *DynamicMap) GetPlayer(id string) (PlayerState, bool)` | `id`: player ID. | Current state and existence flag. | Returns a copy, not the internal pointer. |
| `Snapshot` | `func (m *DynamicMap) Snapshot() WorldSnapshot` | None. | Deterministic snapshot. | Players are sorted by ID; occupancy is sorted by `Y` then `X`. |
| `Encounters` | `func (m *DynamicMap) Encounters() []EncounterTemplate` | None. | Deep-copied encounter template slice. | Safe for callers to mutate. |
| `Tick` | `func (m *DynamicMap) Tick(dt float64, step DynamicStepFn) (tick uint64, updatedAt time.Time, updates []PlayerTickUpdate, snapshot WorldSnapshot)` | `dt`: delta time. `step`: movement function. | New tick number, timestamp, per-player updates, final snapshot. | Collision with already-occupied tiles is resolved deterministically using sorted player IDs. |

### `AuthoritativeWorld` constructors

| API | Signature | Parameters | Returns | Errors / Notes |
| --- | --- | --- | --- | --- |
| `NewAuthoritativeWorld` | `func NewAuthoritativeWorld(name string, width, height int, tileSize float64, defaultWalkable bool, cfg AuthoritativeWorldConfig) (*AuthoritativeWorld, error)` | Same parameters as `NewStationaryMapFromDimensions` plus config. | Fully-initialized authoritative world. | Fails if the underlying map construction fails. |
| `NewAuthoritativeWorldFromStationaryMap` | `func NewAuthoritativeWorldFromStationaryMap(sm *StationaryMap, cfg AuthoritativeWorldConfig) (*AuthoritativeWorld, error)` | `sm`: prebuilt map. | Fully-initialized authoritative world. | Fails if map is nil or invalid. |

### `AuthoritativeWorld` methods

| API | Signature | Parameters | Returns | Behavior |
| --- | --- | --- | --- | --- |
| `StationaryMap` | `func (w *AuthoritativeWorld) StationaryMap() *StationaryMap` | None. | Underlying static map pointer. | Read-locked accessor. |
| `Grid` | `func (w *AuthoritativeWorld) Grid() *StationaryMap` | None. | Same map pointer as `StationaryMap`. | Convenience alias used by the world server. |
| `TickCount` | `func (w *AuthoritativeWorld) TickCount() uint64` | None. | Current tick count. | Read-locked accessor. |
| `ConnectPlayer` | `func (w *AuthoritativeWorld) ConnectPlayer(id string) (PlayerState, error)` | `id`: player ID. | Spawned player state. | Chooses a random free walkable tile. |
| `AddPlayer` | `func (w *AuthoritativeWorld) AddPlayer(id string) (PlayerState, error)` | `id`: player ID. | Spawned player state. | Same behavior as `ConnectPlayer`. |
| `AddPlayerAtTile` | `func (w *AuthoritativeWorld) AddPlayerAtTile(id string, tile TilePos) (PlayerState, error)` | `id`: player ID. `tile`: requested spawn. | Spawned player state. | Fails if tile is out of bounds, not walkable, or already occupied. |
| `DisconnectPlayer` | `func (w *AuthoritativeWorld) DisconnectPlayer(id string) bool` | `id`: player ID. | `true` if removed. | Removes player from authoritative state. |
| `RemovePlayer` | `func (w *AuthoritativeWorld) RemovePlayer(id string) bool` | `id`: player ID. | `true` if removed. | Alias-style removal entrypoint. |
| `SetPlayerInput` | `func (w *AuthoritativeWorld) SetPlayerInput(id string, input InputMask) error` | `id`: player ID. `input`: movement intent. | None. | Stored intent is applied on future ticks. |
| `GetPlayer` | `func (w *AuthoritativeWorld) GetPlayer(id string) (PlayerState, bool)` | `id`: player ID. | State and existence flag. | Read-only query. |
| `Snapshot` | `func (w *AuthoritativeWorld) Snapshot() WorldSnapshot` | None. | Full read-only dynamic world snapshot. | Read-only query. |
| `EncounterTemplates` | `func (w *AuthoritativeWorld) EncounterTemplates() []EncounterTemplate` | None. | Deep-copied encounter templates. | Exposes the runtime encounter template set. |
| `Tick` | `func (w *AuthoritativeWorld) Tick(dt float64) TickResult` | `dt`: delta time in seconds. | Full authoritative tick result. | Negative `dt` is clamped to `0`. One tick can move a player at most one tile. |
| `Run` | `func (w *AuthoritativeWorld) Run(ctx context.Context, tickInterval time.Duration) <-chan TickResult` | `ctx`: cancellation context. `tickInterval`: fixed loop interval. | Receive-only channel of tick results. | Non-positive intervals return a closed channel immediately. |

## 3.2 World-server configuration API

### Environment variables currently read by code

| Env var | Type | Default | Meaning |
| --- | --- | --- | --- |
| `PORT` | `int` | `8080` | HTTP server port. |
| `REDIS_ADDR` | `string` | `localhost:6379` | Redis address used for startup/health checks. |
| `WORLD_ID` | `string` | `world-1` | Logical world instance ID returned to clients. |
| `WORLD_WIDTH` | `int` | `100` | Generated world width when no map file is used. |
| `WORLD_HEIGHT` | `int` | `100` | Generated world height when no map file is used. |
| `WORLD_TICK_MS` | `int` | `120` | Fixed simulation tick interval in milliseconds. |
| `WORLD_MAP_FILE` | `string` | `assets/map.txt` | ASCII map file to load. If empty, the world server falls back to a generated rectangular grid. |
| `BATTLE_API_BASE_URL` | `string` | `http://localhost:3001` | Backend base URL used for PvP battle creation. |
| `WILD_POKEMON_MAX_ACTIVE` | `int` | `10` | Target cap for active wild encounters. Values between `1` and `9` are normalized upward to `10`. |
| `WILD_POKEMON_RESPAWN_MIN_SEC` | `int` | `45` | Minimum delay before a removed encounter can respawn. |
| `WILD_POKEMON_RESPAWN_MAX_SEC` | `int` | `120` | Maximum delay before a removed encounter can respawn. |
| `WILD_POKEMON_LIFETIME_MIN_SEC` | `int` | `60` | Minimum live lifetime of a spawned wild encounter before auto-expiry. |
| `WILD_POKEMON_LIFETIME_MAX_SEC` | `int` | `120` | Maximum live lifetime of a spawned wild encounter before auto-expiry. |

### Documented but not currently wired

| Env var | Current state |
| --- | --- |
| `WORLD_TEST_ADDPLAYER_TILE` | Present in `world-server/.env.example` and `world-server/ENVIRONMENT_VARIABLES.md`, but not currently read by `world-server/main.go`. Use `spawnX` and `spawnY` WebSocket query parameters instead. |

## 3.3 World-server HTTP API

### `GET /health`

Returns a JSON health summary for the world server.

#### Response fields

| Field | Type | Meaning |
| --- | --- | --- |
| `status` | `string` | Currently always `"ok"` if the server handled the request. |
| `service` | `string` | Constant `"world-server"`. |
| `worldId` | `string` | Current configured world ID. |
| `worldWidth` | `int` | Loaded or generated map width. |
| `worldHeight` | `int` | Loaded or generated map height. |
| `tickMs` | `int` | Configured tick interval. |
| `players` | `int` | Number of players in the current snapshot. |
| `redis` | `bool` | Whether Redis responded to a ping at request time. |

#### Notes

- This endpoint is used by the black-box test as the readiness probe.
- Redis being down does not currently force a non-200 response from the world server.

### `GET /ws`

Upgrades the HTTP request to a WebSocket connection and auto-registers the client in the world.

#### Query parameters

| Parameter | Required | Meaning |
| --- | --- | --- |
| `playerId` | No | Requested player ID. If omitted, the server creates an auto-generated `p-<n>` ID. |
| `spawnX` | No | Integer tile X coordinate for deterministic spawn. Must be paired with `spawnY`. |
| `spawnY` | No | Integer tile Y coordinate for deterministic spawn. Must be paired with `spawnX`. |

#### Registration behavior

- If `spawnX` and `spawnY` are both provided, the server tries to place the player on that tile.
- If either coordinate is missing or invalid, the upgrade handler returns HTTP `400`.
- If deterministic spawn is omitted, the server picks a random free walkable tile that is not currently occupied by another player or a live wild encounter.
- If the requested tile is occupied by a wild encounter, registration fails with an `error` WebSocket message.

## 3.4 World-server WebSocket client-to-server protocol

All client messages are JSON objects with a `type` field.

### `input`

Updates the player's held movement intent.

```json
{
  "type": "input",
  "input": {
    "up": false,
    "down": true,
    "left": false,
    "right": false
  }
}
```

#### Rules

- Missing `input` produces an `error` response.
- Input is stored until changed; the player does not need to resend every tick unless the state changes.

### `battle_invite_request`

Requests a PvP battle invite against a nearby connected player.

```json
{
  "type": "battle_invite_request",
  "targetPlayerId": "22222222-2222-2222-2222-222222222222",
  "selectedTermIds": ["term-a1", "term-a2"]
}
```

#### Rules

- Both players must be connected, in battle range, and represented by UUID-like IDs.
- A player cannot invite themselves.
- Each player may only participate in one pending invite at a time.

### `battle_invite_response`

Accepts or rejects a pending PvP invite.

```json
{
  "type": "battle_invite_response",
  "inviteId": "invite-1",
  "accept": true,
  "selectedTermIds": ["term-b1"]
}
```

#### Rules

- Only the invited player may respond.
- Missing `accept` produces an `error` response.
- On accept, the world server asynchronously calls the backend battle API to create the PvP battle.

### `wild_battle_started`

Signals that the frontend successfully created a wild battle and the live encounter should be removed from the map.

```json
{
  "type": "wild_battle_started",
  "encounterId": "wild-7"
}
```

#### Rules

- Missing `encounterId` produces an `error` response.
- If the encounter ID exists, the world server removes it from the live map and schedules a respawn.
- This is a runtime world mutation only; it is not validated against a database row or a dedicated encounter endpoint.

### `disconnect`

Requests a clean disconnect.

```json
{
  "type": "disconnect"
}
```

## 3.5 World-server WebSocket server-to-client protocol

### Shared payload structures

#### Map payload

| Field | Type | Meaning |
| --- | --- | --- |
| `width` | `int` | Map width in tiles. |
| `height` | `int` | Map height in tiles. |
| `tileSize` | `float64` | Tile size from the map definition. |
| `walkable` | `[]bool` | Flattened row-major walkability array. |
| `rows` | `[]string` | ASCII rows using map symbols such as `#`, `.`, `G`, `~`, `H`, `D`, `S`. |
| `text` | `string` | Full `map.txt`-format payload. |

#### Player payload

| Field | Type | Meaning |
| --- | --- | --- |
| `ID` | `string` | Player ID. |
| `Tile` | `TilePos` | Current tile. |
| `Input` | `InputMask` | Stored movement intent. |
| `LastHitTerrain` | `bool` | Whether the most recent attempted move hit terrain. |
| `LastBlockedByPeer` | `bool` | Whether the most recent attempted move was blocked by another player. |
| `LastEnteredTile` | `bool` | Whether the most recent tick actually moved the player. |
| `LastTick` | `uint64` | Most recent authoritative tick number seen by that player state. |

#### Snapshot payload

| Field | Type | Meaning |
| --- | --- | --- |
| `Tick` | `uint64` | Snapshot tick number. |
| `UpdatedAt` | `timestamp` | Snapshot generation time. |
| `Players` | `[]PlayerState` | Authoritative player states. |
| `Occupancy` | `[]TileOccupancy` | Occupied tiles and player IDs. |

#### Wild encounter payload

| Field | Type | Meaning |
| --- | --- | --- |
| `id` | `string` | Runtime encounter ID, for example `wild-3`. |
| `species` | `string` | Encounter species/name. |
| `level` | `int` | Runtime level currently chosen uniformly from `1..4`. |
| `tile` | `TilePos` | Current map tile occupied by the encounter. |

### Message types

#### `connected`

Sent immediately after the socket is accepted and before registration finishes.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"connected"` |
| `worldId` | Yes | Logical world ID. |
| `map` | Yes | Current map payload. |
| `pokemons` | Yes when present | Current live wild encounters. |

#### `player_added`

Sent after successful player registration.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"player_added"` |
| `worldId` | Yes | Logical world ID. |
| `playerId` | Yes | Registered player ID. |
| `map` | Yes | Current map payload. |
| `player` | Yes | Registered player state. |
| `pokemons` | Yes when present | Current live wild encounters. |

#### `world_tick`

Sent every tick.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"world_tick"` |
| `worldId` | Yes | Logical world ID. |
| `tick` | Yes | Tick counter. |
| `snapshot` | Yes | Authoritative world snapshot after the tick. |
| `pokemons` | Yes when present | Current live wild encounters after expiry/respawn processing. |

#### `player_disconnected`

Acknowledges a clean disconnect.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"player_disconnected"` |
| `worldId` | Yes | Logical world ID. |

#### `battle_invite_received`

Sent to the invite target.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"battle_invite_received"` |
| `inviteId` | Yes | Pending invite ID. |
| `fromPlayerId` | Yes | Inviter's player ID. |
| `expiresAt` | Yes | Expiration timestamp in RFC3339 format. |

#### `battle_invite_pending`

Sent to the inviter after a valid invite is created.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"battle_invite_pending"` |
| `inviteId` | Yes | Pending invite ID. |
| `toPlayerId` | Yes | Target player ID. |
| `expiresAt` | Yes | Expiration timestamp in RFC3339 format. |

#### `battle_invite_rejected`

Sent to the inviter when the target rejects.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"battle_invite_rejected"` |
| `inviteId` | Yes | Invite ID. |
| `byPlayerId` | Yes | Rejecting player ID. |

#### `battle_invite_expired`

Sent to both parties when an invite times out.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"battle_invite_expired"` |
| `inviteId` | Yes | Invite ID. |

#### `battle_invite_failed`

Sent when validation or battle creation fails.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"battle_invite_failed"` |
| `inviteId` | Optional | Invite ID if known. |
| `reason` | Yes | Human-readable failure reason. |

#### `battle_invite_accepted`

Sent to both parties after the backend battle API successfully creates the PvP battle.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"battle_invite_accepted"` |
| `inviteId` | Yes | Invite ID. |
| `battleId` | Yes | Backend-created battle ID. |
| `playerAId` | Yes | Inviter's player ID. |
| `playerBId` | Yes | Target player's ID. |

#### `error`

Sent when the world server rejects a request or cannot process a message.

| Field | Present | Meaning |
| --- | --- | --- |
| `type` | Yes | `"error"` |
| `error` | Yes | Human-readable error string. |

## 3.6 Behavioral guarantees and limitations

### Movement rules

- The world is tile-based. One authoritative tick can move a player by at most one tile.
- Movement into walls or out-of-bounds space is rejected as a terrain hit.
- Movement into an occupied tile is rejected as player blocking.
- Tick resolution is deterministic with respect to sorted player IDs.

### Spawn rules

- Player random spawn chooses any walkable tile that is not occupied by another player or a live wild encounter.
- Wild spawn chooses any walkable tile that is not occupied by another player or a live wild encounter.
- Current live wild spawning does not restrict placement to grass.

### Wild encounter rules

- Wild encounters have runtime-generated IDs in the form `wild-<n>`.
- Runtime level is random in the inclusive range `1..4`.
- Runtime lifetimes and respawn delays are randomized within configured min/max ranges.
- When wild spawning is enabled, the hub attempts to maintain at least `10` live encounters, because the current normalization logic raises any positive max below `10` up to the minimum active count.

### Integration limits

- The world server uses the backend API only for PvP battle creation, not for wild encounter validation.
- The frontend currently sends `encounterId`, `species`, and `level` to the backend wild-battle endpoint directly.
- Database-backed term ownership and XP updates happen after the wild battle is completed in the backend, not during live world spawn generation.

## 4. Full Testing Documentation

## 4.1 Test organization overview

| Test scope | Location | Style | What it validates |
| --- | --- | --- | --- |
| Map parser and terrain model | `backend/map/tile_test.go` | Unit tests | ASCII parsing, tile kinds, walkability, validation failures. |
| Encounter template loading | `backend/map/encounters_test.go` | Unit tests | Encounter asset parsing and defensive copy behavior. |
| Authoritative world logic | `backend/map/world_test.go` | Unit and concurrency tests | Movement, occupancy, random spawn, lifecycle APIs, tick determinism. |
| World hub wild encounter logic | `world-server/main_wild_pokemon_test.go` | In-process service tests | Wild seeding, player/wild collision blocking, spawn rejection, and random spawn avoidance. |
| World hub PvP invite logic | `world-server/main_battle_invite_test.go` | In-process service tests | Invite success, rejection, acceptance, expiry, and validation failures. |
| World server handler integration | `world-server/test/world_test.go` | In-process WebSocket integration | End-to-end registration, input submission, and snapshot consistency through `httptest`. |
| World server black-box process test | `world-server/test/blackbox_ws_test.go` | External-process integration | Real `go run .` boot, health readiness, WebSocket protocol, and snapshot consistency. |

## 4.2 Setup and teardown conventions by suite

### `backend/map/tile_test.go`

- Uses temp files created under `t.TempDir()` for file-based ASCII map parsing.
- No external services are required.
- Teardown is automatic through Go's test temporary directory cleanup.

### `backend/map/encounters_test.go`

- Uses temp files for encounter asset parsing tests.
- No external services are required.
- The copy test mutates returned data to prove the package protects internal state.

### `backend/map/world_test.go`

- Builds in-memory ASCII worlds with helper `newWorldFromASCII`.
- Uses direct API calls to `AuthoritativeWorld`.
- Concurrency coverage is implemented with goroutines and a synchronization channel for simultaneous `SetPlayerInput` calls.
- No external services are required.

### `world-server/main_wild_pokemon_test.go`

- Constructs a real `AuthoritativeWorld` and a `worldHub` in memory.
- Uses seeded RNG and fixed clocks where deterministic outcomes are required.
- Reads hub responses from buffered client channels instead of a live socket.

### `world-server/main_battle_invite_test.go`

- Uses a fake `battleCreator` to avoid calling the backend during tests.
- Builds an in-memory world with two or three players placed on exact tiles.
- Uses buffered fake WebSocket clients.
- Controls time by injecting a clock function into `worldHubConfig`.

### `world-server/test/world_test.go`

- Starts `worldHub.run` in a goroutine with a cancellable context.
- Exposes `/ws` through `httptest.NewServer`.
- Connects three real WebSocket clients against the in-process handler.
- Teardown closes sockets, cancels context, and shuts down the test server.

### `world-server/test/blackbox_ws_test.go`

- Reserves an ephemeral TCP port.
- Starts a real `go run .` world-server process.
- Waits for `GET /health` to return HTTP `200`.
- Uses three real WebSocket clients against the spawned process.
- Teardown cancels the process context and kills the process if it does not exit in time.

## 4.3 Detailed scenario-to-test mapping

### A. Map parsing and terrain semantics

| Test method | Scenario | Setup | Inputs | Expected oracle |
| --- | --- | --- | --- | --- |
| `TestNewStationaryMap_FromASCIIFile` | Build a map from a `map.txt`-style file. | Temp file with width, height, tile size, and two rows. | `"3\n2\n1\nS#~\nGHD\n"` | Map dimensions are correct; `S` becomes `TilePath`; `~` becomes `TileWater`; walkability matches terrain. |
| `TestStationaryMap_TileAt_InBoundsAndOutOfBounds` | Query valid and invalid tiles. | In-memory ASCII map with `S`, `#`, `G`, `~`. | Several `TilePos` values, including negative and oversized coordinates. | In-bounds tiles return the expected `TileKind`; out-of-bounds returns `ok == false`. |
| `TestBuildStationaryMapFromASCII_ParsesKindsAndWalkability` | Parse all supported ASCII tile symbols. | In-memory 3x3 ASCII map. | `S`, `.`, `G`, `#`, `~`, `H`, `D` | Every representative tile has the expected `TileKind` and walkability flag. |
| `TestBuildStationaryMapFromASCII_SpawnMarkerActsAsPathTile` | Verify legacy spawn marker compatibility. | In-memory map with a centered `S`. | `TilePos{1,1}` | `S` is stored as `TilePath` and remains walkable. |
| `TestBuildStationaryMapFromASCII_ValidationErrors` | Reject malformed map definitions. | Table-driven subtests. | Empty rows, inconsistent widths, unsupported characters, zero tile size. | Every malformed input returns an error. |
| `TestBuildStationaryMapFromASCII_BuildsExpectedMap` | Spot-check a larger representative route map. | Large in-memory ASCII map. | Grass, water, and house sample tiles. | Dimensions match the source rows, and representative terrain tiles decode correctly. |

### B. Encounter asset loading

| Test method | Scenario | Setup | Inputs | Expected oracle |
| --- | --- | --- | --- | --- |
| `TestLoadEncounterTemplatesFromFile` | Parse encounter templates from an asset file. | Temp `encounters.txt`. | Two encounter lines with comments and pipe-delimited moves. | Returns two `EncounterTemplate` values with exact parsed name, level, HP, power, and moves. |
| `TestDynamicMap_EncountersReturnsCopy` | Ensure callers cannot mutate internal encounter templates. | `DynamicMap` with at least one encounter template. | Mutate the returned encounter name and move list. | Internal `m.encounters` remains unchanged. |

### C. Authoritative world simulation

| Test method | Scenario | Setup | Inputs | Expected oracle |
| --- | --- | --- | --- | --- |
| `TestAuthoritativeWorld_TickUpdatesPlayers` | Single player moves right one tile. | One-row walkable map, player at `(0,0)`. | `SetPlayerInput("p1", InRight)` then `Tick(0.7)`. | Tick becomes `1`; player enters `(1,0)`; snapshot occupancy matches the new tile. |
| `TestAuthoritativeWorld_DiscreteMovement_OneTilePerTick` | Large `dt` does not cause multi-tile movement. | Six-tile row, player at `(0,0)`. | `Tick(5.0)` with `InRight`. | Player moves only to `(1,0)`. |
| `TestAuthoritativeWorld_BlocksMoveIntoOccupiedTile` | Later mover is blocked by a tile another player already occupies. | Row of three tiles, players at both ends. | Left player moves right; right player moves left. | One player advances to the center, the other is blocked; final occupancy remains collision-free. |
| `TestAuthoritativeWorld_ConcurrentFivePlayers_NextTickMatchesExpectedMap` | Simultaneous input writes preserve deterministic next-tick behavior. | Three-row map with five players and one wall. | Concurrent `SetPlayerInput` calls followed by `Tick(1.0)`. | Exact expected tile layout, correct terrain blocking, and correct blocked-by-player state. |
| `TestAuthoritativeWorld_PlayerLifecycleAndValidation` | Cover invalid construction and player lifecycle errors. | Small walkable map. | Empty player ID, duplicate ID, missing player input, remove missing player. | Construction and API validation failures produce errors; remove semantics remain correct. |
| `TestAuthoritativeWorld_AddPlayerAtTile_ValidationAndPlacement` | Validate fixed spawn rules. | Two-row map with one wall. | Valid tile, wall tile, out-of-bounds tile, occupied tile. | Correct placement on valid tile; explicit errors for invalid spawn choices. |
| `TestAuthoritativeWorld_TickNegativeDTClampsAndOrders` | Negative delta time is clamped and output ordering remains deterministic. | Two-player 2x2 map. | `Tick(-1)` after setting inputs. | Result `DT == 0`; no movement occurs; updates and snapshot are still sorted deterministically. |
| `TestAuthoritativeWorld_ConnectDisconnect_TracksOccupancy` | Connect and disconnect update occupancy correctly. | Map with a single walkable spawn tile. | `ConnectPlayer`, duplicate connect, `DisconnectPlayer`. | One player is placed, duplicate connect fails, disconnect clears occupancy and player state. |
| `TestAuthoritativeWorld_ConnectPlayer_UsesRandomWalkableSpawn` | Random spawn ignores the legacy `S` marker as a fixed forced spawn. | Row `"S..."` with seeded RNG. | `ConnectPlayer("p1")` | Player is spawned at the seeded random walkable tile, not necessarily the `S` tile. |
| `TestAuthoritativeWorld_ConnectPlayer_UsesOnlyWalkableTileWhenConstrained` | Spawn succeeds when only one walkable tile exists. | 2x2 map with one walkable tile. | `ConnectPlayer("p1")` | Player spawns on the only legal tile. |
| `TestAuthoritativeWorld_ConnectPlayer_FailsWhenNoFreeWalkableSpawn` | Spawn fails if all walkable tiles are occupied. | 1x1 walkable map with one existing player. | Second `ConnectPlayer`. | Returns an error. |
| `TestAuthoritativeWorld_ConnectPlayer_FailsWithoutWalkableSpawn` | Spawn fails if the map has no walkable tiles. | 2x2 all-wall map. | `ConnectPlayer("p1")` | Returns an error. |
| `TestAuthoritativeWorld_Run_NonPositiveIntervalReturnsClosedChannel` | Guard behavior for invalid run intervals. | One-tile world. | `Run(context.Background(), 0)` | Returned channel is already closed. |

### D. World hub wild encounter management

| Test method | Scenario | Setup | Inputs | Expected oracle |
| --- | --- | --- | --- | --- |
| `TestWorldHub_SeedsWildPokemonUpToCap` | Wild encounters are seeded immediately when enabled. | 4x4 walkable world, seeded RNG, fixed clock, configured `maxWildPokemon: 5`. | Construct `worldHub`. | The hub contains `minimumWildPokemonActive` live encounters, all on unique walkable tiles, each with level `1..4`. |
| `TestWorldHub_BlocksMoveIntoWildPokemonTile` | Player movement into a live wild encounter tile is suppressed. | 3x1 walkable world, one player at `(0,0)`, one encounter at `(1,0)`. | Set input `InRight`, then tick. | Player remains at spawn; held input is restored; encounter remains active. |
| `TestWorldHub_HandleRegisterRejectsWildPokemonSpawnTile` | Deterministic player spawn cannot overlap a wild encounter. | 2x1 walkable world, one encounter at `(1,0)`. | Registration request with `spawnX=1, spawnY=0`. | Client receives `error` containing `"spawn tile occupied by pokemon"`; no player is added. |
| `TestWorldHub_HandleRegisterRandomSpawnAvoidsWildPokemonTile` | Random player spawn excludes occupied encounter tiles. | 3x1 walkable world, one encounter at `(1,0)`. | Registration request without explicit spawn. | Client receives `player_added` and the chosen tile is not `(1,0)`. |

### E. World hub PvP invite handling

| Test method | Scenario | Setup | Inputs | Expected oracle |
| --- | --- | --- | --- | --- |
| `TestWorldHub_BattleInviteRequestSuccess` | Valid invite sends the correct pending and received messages. | In-memory world with nearby players `A` and `B`, fake battle creator. | `battle_invite_request` from `A` to `B`. | Invite map contains one pending invite; `A` gets `battle_invite_pending`; `B` gets `battle_invite_received`. |
| `TestWorldHub_BattleInviteRejectNotifiesInviter` | Rejecting an invite cleans it up and informs the inviter. | Same setup with one pending invite. | `battle_invite_response` with `accept: false`. | Inviter receives `battle_invite_rejected`; invite storage is cleared. |
| `TestWorldHub_BattleInviteAcceptCreatesBattleAndNotifiesBoth` | Accepting an invite calls the backend creator once and notifies both sides. | Same setup with selected term IDs for both players. | `battle_invite_response` with `accept: true`. | Fake creator is called once with correct players and term IDs; both clients receive `battle_invite_accepted` with the same `battleId`. |
| `TestWorldHub_BattleInviteExpiryAndLateAccept` | Expired invites notify both parties and reject late accept attempts. | Clock-injected hub with one pending invite. | Advance time past `battleInviteTTL`, then accept late. | Both clients receive `battle_invite_expired`; late accept receives `battle_invite_failed`. |
| `TestWorldHub_BattleInviteValidationFailures` | Reject invalid invites early. | Nearby players `A` and `B`, plus far player `C`. | Self invite, invite to disconnected target, invite to out-of-range target, duplicate invite while another is pending. | Every invalid case yields `battle_invite_failed`. |

### F. WebSocket handler integration

| Test method | Scenario | Setup | Inputs | Expected oracle |
| --- | --- | --- | --- | --- |
| `TestWorldServer_WS_ThreeClientsFixedSpawn_MoveDown_SameSnapshot` | Three live WebSocket clients move in the same tick and converge on one authoritative snapshot. | In-process hub, `httptest` server, three deterministic spawns `(0,1)`, `(0,2)`, `(0,3)`. | Each client sends an `input` message with `down: true`. | Every client eventually sees the same `world_tick` snapshot with expected tiles `(0,2)`, `(0,3)`, `(0,4)` at the same tick number. |

### G. Black-box process integration

| Test method | Scenario | Setup | Inputs | Expected oracle |
| --- | --- | --- | --- | --- |
| `TestWorldServerBlackBox_ThreeClientsFixedSpawn_MoveDown_SameSnapshot` | The compiled runtime process exposes the same behavior as the in-process test. | Spawn real `go run .` process on an ephemeral port, wait for `/health`, connect three WebSocket clients. | Same deterministic spawn positions and downward input as the in-process integration test. | All clients receive matching authoritative snapshots at the same tick, proving the executable behaves correctly outside the test harness. |

## 4.4 Boundary conditions and error handling covered by the test suite

| Category | Covered cases |
| --- | --- |
| Map validation | Empty ASCII maps, inconsistent row widths, unsupported tile characters, invalid tile size. |
| Coordinate validation | Out-of-bounds tile queries and invalid deterministic spawn coordinates. |
| Player lifecycle | Empty player IDs, duplicate IDs, missing players, remove/disconnect idempotence. |
| Movement | Terrain blocking, player blocking, zero or negative delta time, discrete one-tile movement. |
| Spawn logic | Only-walkable-tile case, no-free-walkable-tile case, no-walkable-map case, random spawn determinism. |
| Wild encounters | Spawn uniqueness, level range, suppression of movement into encounter tiles, spawn rejection on occupied encounter tiles. |
| Invite protocol | Self invite, disconnected target, range violation, duplicate pending invite, rejection, acceptance, expiration, late response. |
| Deployment realism | In-process handler integration and real-process black-box boot and WebSocket interaction. |

## 4.5 TA guideline

### 1. How the tests are organized

- Start with `backend/map/tile_test.go` and `backend/map/encounters_test.go` for the smallest, easiest-to-read unit tests.
- Then review `backend/map/world_test.go` for the authoritative simulation logic.
- Next review `world-server/main_wild_pokemon_test.go` and `world-server/main_battle_invite_test.go` for service-layer logic around the world hub.
- Finally review `world-server/test/world_test.go` and `world-server/test/blackbox_ws_test.go` for end-to-end WebSocket behavior.

### 2. What aspects of the system they validate

- Terrain parsing and walkability.
- Authoritative movement and collision resolution.
- Player spawn rules and occupancy tracking.
- World tick determinism and snapshot ordering.
- Wild encounter seeding, blocking, removal, and spawn safety.
- PvP invite validation and backend battle creation bridging.
- Live WebSocket correctness both in-process and as a spawned executable.

### 3. How to install and run the tests

#### Prerequisites

- Go `1.25.x`
- No PostgreSQL dependency for this subsystem's tests.
- No Redis dependency for this subsystem's tests.

#### Recommended commands

Commands below are split into "currently runnable" and "intended full coverage" because the present repository state contains two test harness issues described in Section 4.6.

From the repository root:

```bash
go test ./backend/map -count=1
```

From the `world-server/` directory:

```bash
go test . -count=1
```

#### Useful focused commands

Map-only simulation tests:

```bash
go test ./backend/map -run TestAuthoritativeWorld -count=1
```

World hub wild encounter tests:

```bash
cd world-server
go test ./... -run TestWorldHub_ -count=1
```

Black-box executable test only:

```bash
cd world-server
go test ./test -run TestWorldServerBlackBox -count=1
```

#### What a TA should expect

- The `backend/map` tests are intended to run quickly and require no network services.
- The `world-server` tests are intended to run without external infrastructure.
- The black-box test briefly compiles and launches the world server as a subprocess, then terminates it automatically.
- The exact current pass/fail status of those commands is recorded in Section 4.6.

## 4.6 Current verification status on the checked repository state

The following commands were executed while preparing this document:

| Command | Result | Observation |
| --- | --- | --- |
| `go test ./backend/map -count=1` | Fails | `TestAuthoritativeWorld_BlocksMoveIntoOccupiedTile` currently expects the second player to remain at `(1,0)`, but the current implementation leaves that player at `(2,0)` and keeps two occupied tiles. |
| `cd world-server && go test . -count=1` | Passes | The package-local world-server tests in `main_wild_pokemon_test.go` and `main_battle_invite_test.go` run successfully. |
| `cd world-server && go test ./test -count=1` | Does not compile | `world-server/test/world_test.go` references unexported symbols from package `main`, such as `playerSeq`, `newWorldHub`, `buildWSMapState`, `makeWSHandler`, `wsClientMessage`, and `wsServerMessage`. |

### Practical implication for submission

- The documentation above reflects the intended structure and coverage of the world-server and map test suites.
- Before final submission, the team should resolve the failing map collision test and the `world-server/test` package visibility issue so the documented full test workflow is actually runnable end-to-end.

## 5. Suggested report wording for this subsystem

If the final report needs a short subsystem summary, the current implementation can be described as follows:

> The world-server and map subsystem implements a server-authoritative, tile-based overworld. Static terrain is loaded from an ASCII map file into `StationaryMap`, dynamic player and occupancy state is maintained by `DynamicMap`, and `AuthoritativeWorld` advances the simulation on a fixed tick. The world server exposes the live world through a WebSocket protocol that supports player registration, movement, battle invites, and wild encounter updates. Wild encounters are currently runtime-managed and in-memory rather than database-backed; persistence begins only after a completed battle in the backend service.
