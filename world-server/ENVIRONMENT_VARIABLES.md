## World Server Variables and Defaults

| Env Var | Type | Default | Used For |
|---|---:|---|---|
| `PORT` | int | `8080` | HTTP server port (`:8080`) |
| `REDIS_URL` | string | `""` | Preferred Redis URL (supports `redis://` and `rediss://`); if set and valid, takes precedence over `REDIS_ADDR` |
| `REDIS_ADDR` | string | `localhost:6379` | Redis address for presence / shared runtime metadata |
| `WORLD_ID` | string | `world-1` | Logical world/map instance ID |
| `WORLD_WIDTH` | int | `100` | Grid/map width |
| `WORLD_HEIGHT` | int | `100` | Grid/map height |
| `WORLD_MAP_FILE` | string | `assets/map.txt` | Optional ASCII map file path (width/height ignored when provided) |
| `WORLD_TICK_MS` | int | `120` | Server tick interval in milliseconds (e.g. 120ms = ~8.3 ticks/sec) |
| `BATTLE_API_BASE_URL` | string | `http://localhost:3001` | Backend API base URL used for battle invite battle-creation calls and wild catalog bootstrap |
| `WILD_SPECIES` | string CSV | `""` | Optional explicit species list for wild encounters (comma-separated, deduplicated) |
| `WILD_POKEMON_MAX_ACTIVE` | int | `10` | Maximum active wild encounters; values between `1` and `9` are normalized to minimum `10` |
| `WILD_POKEMON_RESPAWN_MIN_SEC` | int | `45` | Minimum respawn delay between wild encounter spawns |
| `WILD_POKEMON_RESPAWN_MAX_SEC` | int | `120` | Maximum respawn delay between wild encounter spawns |
| `WILD_POKEMON_LIFETIME_MIN_SEC` | int | `60` | Minimum lifetime before an unengaged wild encounter expires |
| `WILD_POKEMON_LIFETIME_MAX_SEC` | int | `120` | Maximum lifetime before an unengaged wild encounter expires |
| `WORLD_TEST_ADDPLAYER_TILE` | string | `""` | Optional deterministic register-time spawn tile for testing (`x,y`, e.g. `3,4`) |
