## World Server Variables and Defaults

| Env Var | Type | Default | Used For |
|---|---:|---|---|
| `PORT` | int | `8080` | HTTP server port (`:8080`) |
| `REDIS_ADDR` | string | `localhost:6379` | Redis address for presence / shared runtime metadata |
| `WORLD_ID` | string | `world-1` | Logical world/map instance ID |
| `WORLD_WIDTH` | int | `100` | Grid/map width |
| `WORLD_HEIGHT` | int | `100` | Grid/map height |
| `WORLD_TICK_MS` | int | `50` | Server tick interval in milliseconds (e.g. 50ms = 20 ticks/sec) |

