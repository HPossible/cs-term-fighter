import { useEffect, useMemo, useRef, useState } from 'react'
import { PlayerInfoPanel } from '../components/world/PlayerInfoPanel'
import { WorldCanvas } from '../components/world/WorldCanvas'
import '../styles/world.css'
import type { GridPosition, TerrainTile, TileType, WorldConfig, WorldPlayer } from '../types/world'

const WORLD: WorldConfig = {
  width: 40,
  height: 24,
  tileSize: 28,
}

const LOCAL_PLAYER_ID = 'you'
const STEP_DURATION_MS = 130
const REPEAT_DELAY_MS = 80

const MOVE_KEYS: Record<string, GridPosition> = {
  ArrowUp: { x: 0, y: -1 },
  ArrowDown: { x: 0, y: 1 },
  ArrowLeft: { x: -1, y: 0 },
  ArrowRight: { x: 1, y: 0 },
  w: { x: 0, y: -1 },
  s: { x: 0, y: 1 },
  a: { x: -1, y: 0 },
  d: { x: 1, y: 0 },
}

const MOCK_REMOTE_PLAYERS: WorldPlayer[] = [
  {
    id: 'alpha',
    username: 'Kelvin',
    elo: 1210,
    avatarUrl: '/avatars/kelvin.png',
    color: '#22d3ee',
    position: { x: 8, y: 16 },
  },
  {
    id: 'beta',
    username: 'Teodors',
    elo: 1375,
    avatarUrl: '/avatars/teodors.png',
    color: '#fb7185',
    position: { x: 18, y: 7 },
  },
  {
    id: 'gamma',
    username: 'Fuyi',
    elo: 1425,
    avatarUrl: '/avatars/fuyi.png',
    color: '#a3e635',
    position: { x: 30, y: 14 },
  },
]

function clampPosition(next: GridPosition): GridPosition {
  const x = Math.min(Math.max(next.x, 0), WORLD.width - 1)
  const y = Math.min(Math.max(next.y, 0), WORLD.height - 1)
  return { x, y }
}

function tileKey(position: GridPosition): string {
  return `${position.x},${position.y}`
}

function generateTerrain(world: WorldConfig): TerrainTile[] {
  const terrain: TerrainTile[] = []

  for (let y = 0; y < world.height; y += 1) {
    for (let x = 0; x < world.width; x += 1) {
      let type: TileType = 'grass'

      const onMainPath = y === 11 || y === 12 || x === 20 || x === 21 || y === 6 || y === 18
      const onCreek = (x >= 28 && x <= 34 && y >= 4 && y <= 9) || (x >= 32 && x <= 35 && y >= 9 && y <= 16)
      const onForestBlockA = x >= 2 && x <= 12 && y >= 2 && y <= 10
      const onForestBlockB = x >= 25 && x <= 37 && y >= 15 && y <= 22
      const onForestBlockC = x >= 2 && x <= 12 && y >= 14 && y <= 22
      const onForestTrailA = onForestBlockA && (y === 6 || x === 6 || x === 9 || (x >= 4 && x <= 10 && y === 4))
      const onForestTrailB = onForestBlockB && (y === 18 || x === 30 || x === 34 || (x >= 28 && x <= 35 && y === 20))
      const onForestTrailC = onForestBlockC && (y === 17 || x === 6 || x === 10 || (x >= 4 && x <= 11 && y === 20))
      const inForest = onForestBlockA || onForestBlockB || onForestBlockC
      const onForestTrail = onForestTrailA || onForestTrailB || onForestTrailC

      if (onMainPath) {
        type = 'path'
      } else if (onCreek) {
        type = 'water'
      } else if (onForestTrail) {
        type = 'path'
      } else if (inForest && (x + y) % 3 === 0) {
        type = 'tree'
      } else if (inForest && (x * 7 + y * 9) % 8 === 0) {
        type = 'tall_grass'
      } else if ((x * 7 + y * 11) % 13 === 0) {
        type = 'tall_grass'
      } else if ((x * 5 + y * 3) % 23 === 0) {
        type = 'flower'
      } else if ((x * 13 + y * 17) % 71 === 0) {
        type = 'rock'
      }

      terrain.push({ x, y, type })
    }
  }

  return terrain
}

function isWalkable(type: TileType): boolean {
  return type !== 'tree' && type !== 'rock' && type !== 'water'
}

export function WorldPage() {
  const [selfPosition, setSelfPosition] = useState<GridPosition>({ x: 4, y: 11 })
  const [selfRenderPosition, setSelfRenderPosition] = useState<GridPosition>({ x: 4, y: 11 })
  const [selectedPlayerId, setSelectedPlayerId] = useState<string | null>(null)
  const selfPositionRef = useRef<GridPosition>({ x: 4, y: 11 })
  const selfRenderPositionRef = useRef<GridPosition>({ x: 4, y: 11 })
  const activeKeysRef = useRef<Set<string>>(new Set())
  const activeDirectionRef = useRef<GridPosition | null>(null)
  const lastStepAtRef = useRef(0)
  const animationRef = useRef<{
    startAt: number
    from: GridPosition
    to: GridPosition
  } | null>(null)
  const animationFrameIdRef = useRef(0)
  const terrain = useMemo(() => generateTerrain(WORLD), [])
  const terrainByTile = useMemo(() => {
    const map = new Map<string, TileType>()
    for (const tile of terrain) {
      map.set(`${tile.x},${tile.y}`, tile.type)
    }
    return map
  }, [terrain])
  const occupiedTiles = useMemo(() => {
    return new Set(MOCK_REMOTE_PLAYERS.map((player) => tileKey(player.position)))
  }, [])

  useEffect(() => {
    selfPositionRef.current = selfPosition
  }, [selfPosition])

  useEffect(() => {
    selfRenderPositionRef.current = selfRenderPosition
  }, [selfRenderPosition])

  useEffect(() => {
    const pickDirection = (): GridPosition | null => {
      const priority = ['ArrowUp', 'w', 'ArrowDown', 's', 'ArrowLeft', 'a', 'ArrowRight', 'd']
      for (const key of priority) {
        if (activeKeysRef.current.has(key)) {
          return MOVE_KEYS[key]
        }
      }
      return null
    }

    const beginStepIfPossible = (timestamp: number) => {
      if (animationRef.current || !activeDirectionRef.current) {
        return
      }
      if (timestamp - lastStepAtRef.current < REPEAT_DELAY_MS) {
        return
      }

      const current = selfPositionRef.current
      const target = clampPosition({
        x: current.x + activeDirectionRef.current.x,
        y: current.y + activeDirectionRef.current.y,
      })
      if (target.x === current.x && target.y === current.y) {
        return
      }
      if (occupiedTiles.has(tileKey(target))) {
        return
      }
      const terrainType = terrainByTile.get(tileKey(target)) ?? 'grass'
      if (!isWalkable(terrainType)) {
        return
      }

      animationRef.current = {
        startAt: timestamp,
        from: selfRenderPositionRef.current,
        to: target,
      }
      lastStepAtRef.current = timestamp
    }

    const tick = (timestamp: number) => {
      beginStepIfPossible(timestamp)

      if (animationRef.current) {
        const progress = Math.min((timestamp - animationRef.current.startAt) / STEP_DURATION_MS, 1)
        const nextRenderPosition = {
          x: animationRef.current.from.x + (animationRef.current.to.x - animationRef.current.from.x) * progress,
          y: animationRef.current.from.y + (animationRef.current.to.y - animationRef.current.from.y) * progress,
        }
        selfRenderPositionRef.current = nextRenderPosition
        setSelfRenderPosition(nextRenderPosition)

        if (progress >= 1) {
          selfPositionRef.current = animationRef.current.to
          selfRenderPositionRef.current = animationRef.current.to
          setSelfPosition(animationRef.current.to)
          setSelfRenderPosition(animationRef.current.to)
          animationRef.current = null
        }
      }

      animationFrameIdRef.current = window.requestAnimationFrame(tick)
    }

    const handleKeyDown = (event: KeyboardEvent) => {
      const key = event.key.length === 1 ? event.key.toLowerCase() : event.key
      const delta = MOVE_KEYS[key]
      if (!delta) {
        return
      }
      event.preventDefault()
      activeKeysRef.current.add(key)
      activeDirectionRef.current = pickDirection()
    }

    const handleKeyUp = (event: KeyboardEvent) => {
      const key = event.key.length === 1 ? event.key.toLowerCase() : event.key
      if (!MOVE_KEYS[key]) {
        return
      }
      activeKeysRef.current.delete(key)
      activeDirectionRef.current = pickDirection()
    }

    const handleBlur = () => {
      activeKeysRef.current.clear()
      activeDirectionRef.current = null
    }

    animationFrameIdRef.current = window.requestAnimationFrame(tick)
    window.addEventListener('keydown', handleKeyDown)
    window.addEventListener('keyup', handleKeyUp)
    window.addEventListener('blur', handleBlur)

    return () => {
      window.removeEventListener('keydown', handleKeyDown)
      window.removeEventListener('keyup', handleKeyUp)
      window.removeEventListener('blur', handleBlur)
      window.cancelAnimationFrame(animationFrameIdRef.current)
    }
  }, [occupiedTiles, terrainByTile])

  const players = useMemo<WorldPlayer[]>(() => {
    return [
      {
        id: LOCAL_PLAYER_ID,
        username: 'You',
        elo: 1200,
        avatarUrl: '/avatars/you.png',
        color: '#60a5fa',
        position: selfPosition,
        renderPosition: selfRenderPosition,
        isSelf: true,
      },
      ...MOCK_REMOTE_PLAYERS,
    ]
  }, [selfPosition, selfRenderPosition])

  const selectedPlayer = selectedPlayerId
    ? players.find((player) => player.id === selectedPlayerId) ?? null
    : null

  return (
    <main className="world-layout">
      <section className="world-main">
        <header className="world-header">
          <h1>CS Term Fighter World</h1>
          <p>
            Local mode. Move with WASD or arrows. Position: ({selfPosition.x}, {selfPosition.y})
          </p>
        </header>
        <WorldCanvas
          world={WORLD}
          terrain={terrain}
          players={players}
          selectedPlayerId={selectedPlayerId}
          onPlayerClick={(player) => setSelectedPlayerId(player?.id ?? null)}
        />
      </section>
      <PlayerInfoPanel player={selectedPlayer} />
    </main>
  )
}
