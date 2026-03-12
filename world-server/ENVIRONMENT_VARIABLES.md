## World Server Variables and Defaults

| Env Var | Type | Default | Used For |
|---|---:|---|---|
| `PORT` | int | `8080` | HTTP server port (`:8080`) |
| `REDIS_URL` | string | `""` | Preferred Redis connection URL (supports auth/TLS via `redis://` or `rediss://`). If set, `REDIS_ADDR` is ignored. |
| `REDIS_ADDR` | string | `localhost:6379` | Redis address for presence / shared runtime metadata |
| `WORLD_ID` | string | `world-1` | Logical world/map instance ID |
| `WORLD_WIDTH` | int | `100` | Grid/map width |
| `WORLD_HEIGHT` | int | `100` | Grid/map height |
| `WORLD_MAP_FILE` | string | `assets/map.txt` | Optional ASCII map file path (width/height ignored when provided) |
| `WORLD_TICK_MS` | int | `120` | Server tick interval in milliseconds (e.g. 120ms = ~8.3 ticks/sec) |
| `WORLD_TEST_ADDPLAYER_TILE` | string | `""` | Optional deterministic register-time spawn tile for testing (`x,y`, e.g. `3,4`) |
