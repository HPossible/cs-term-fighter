# Frontend <-> Backend Map API Layer

This document describes how the frontend should send player input to the world server and render authoritative world updates.

## 1) Frontend API layer to use

Frontend should use `frontend/src/lib/worldSocketApi.ts`.

### Core functions frontend should call

- `defaultWorldSocketURL(): string`
- `new WorldSocketApi(url?)`
- `api.connect()`
- `api.subscribe((event) => { ... })`
- `api.sendInput({ up, down, left, right })`
- `api.bindKeyboardInput(window)` (optional convenience)
- `api.disconnect()`

## 3) Recommended call sequence for rendering

1. Create API instance.
2. Register `subscribe` listener before `connect`.
3. Call `connect()`.
4. Wait for server `player_added` event (player is auto-added during register).
5. Collect keyboard state continuously.
6. Every fixed interval (recommended: same as server tick, default `120ms`), call `sendInput(currentInputState)`.
7. On each `world_tick`, update local render state from `snapshot` and rerender.
8. On unmount/leave, stop interval, unbind keyboard, call `disconnect()`.

## 4) Fixed-interval input send pattern

```ts
import { WorldSocketApi, type MovementInput } from './src/lib/worldSocketApi'

const api = new WorldSocketApi()
let currentInput: MovementInput = { up: false, down: false, left: false, right: false }

const unsubscribe = api.subscribe((event) => {
  if (event.type === 'world_tick' && event.snapshot) {
    // render(event.snapshot, event.map)
  }
})

api.connect()

const flushMs = 50
const timer = window.setInterval(() => {
  api.sendInput(currentInput)
}, flushMs)

// cleanup
window.clearInterval(timer)
unsubscribe()
api.disconnect()
```

Notes:

- `sendInput` is deduplicated in the API layer; sending same state repeatedly is safe.
- `bindKeyboardInput` can replace manual key handling if desired.

## 5) WebSocket message contract

Server endpoint: `ws://<host>:8080/ws` (or configured via `VITE_WORLD_WS_URL`).

### Client -> Server

- Input:
```json
{"type":"input","input":{"up":true,"down":false,"left":false,"right":true}}
```
- Disconnect:
```json
{"type":"disconnect"}
```

### Server -> Client

- `connected`: includes `worldId` and `map`
- `player_added`: includes `playerId`, `player`, `map`
- `world_tick`: includes `tick`, `snapshot`, `map`
- `player_disconnected`
- `error`

## 6) Render model

On each `world_tick` event:

1. Read `snapshot.players` for authoritative positions.
2. Read `snapshot.occupancy` for tile occupancy overlays/interactions.
3. Use `map` payload (`width`, `height`, `tileSize`, `walkable`, `rows`, `text`) to render terrain grid.
   - `rows` are ASCII map rows using backend tile symbols (`#`, `.`, `G`, `~`, `H`, `D`, `S`).
   - `text` is the full `map.txt`-formatted payload (width/height/tileSize + rows).
4. Treat server state as source of truth; client prediction is optional.

## 7) Environment variables

Frontend (`frontend/.env.example`):

- `VITE_WORLD_WS_URL` (full websocket URL)
- `VITE_WORLD_WS_HOST` (host:port override if URL not set)

World server (`world-server/.env.example`):

- `WORLD_TICK_MS` (default `120`)
- `WORLD_TEST_ADDPLAYER_TILE` (optional `x,y` fixed spawn tile for deterministic register-time spawn testing)
