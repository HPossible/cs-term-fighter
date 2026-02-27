import { useEffect, useMemo, useRef, useState } from 'react'
import { PlayerInfoPanel } from '../components/world/PlayerInfoPanel'
import { WorldCanvas } from '../components/world/WorldCanvas'
import {
  clampPosition,
  generateTerrain,
  getStepDurationMs,
  isWalkable,
  tileKey,
} from '../lib/worldLogic'
import '../styles/world.css'
import type { GridPosition, TileType, WorldConfig, WorldPlayer } from '../types/world'

const WORLD: WorldConfig = {
  width: 52,
  height: 31,
  tileSize: 28,
}

const LOCAL_PLAYER_ID = 'you'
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
    durationMs: number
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
    const computeDirection = (): GridPosition | null => {
      const keys = activeKeysRef.current
      const up = keys.has('ArrowUp') || keys.has('w')
      const down = keys.has('ArrowDown') || keys.has('s')
      const left = keys.has('ArrowLeft') || keys.has('a')
      const right = keys.has('ArrowRight') || keys.has('d')

      const x = (right ? 1 : 0) - (left ? 1 : 0)
      const y = (down ? 1 : 0) - (up ? 1 : 0)
      if (x === 0 && y === 0) {
        return null
      }
      return { x: Math.sign(x), y: Math.sign(y) }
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
      }, WORLD)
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
        durationMs: getStepDurationMs(terrainType),
      }
      lastStepAtRef.current = timestamp
    }

    const tick = (timestamp: number) => {
      beginStepIfPossible(timestamp)

      if (animationRef.current) {
        const progress = Math.min(
          (timestamp - animationRef.current.startAt) / animationRef.current.durationMs,
          1,
        )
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
      activeDirectionRef.current = computeDirection()
    }

    const handleKeyUp = (event: KeyboardEvent) => {
      const key = event.key.length === 1 ? event.key.toLowerCase() : event.key
      if (!MOVE_KEYS[key]) {
        return
      }
      activeKeysRef.current.delete(key)
      activeDirectionRef.current = computeDirection()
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
    ? players.find((player) => player.id === selectedPlayerId && !player.isSelf) ?? null
    : null
  const selfPlayer = players.find((player) => player.isSelf)

  if (!selfPlayer) {
    return null
  }

  return (
    <main className="world-layout">
      <section className="world-main">
        <header className="world-header">
          <h1>CS Term Fighter World</h1>
          <p>
            Local mode. Move with WASD or arrows (diagonal supported). Position: ({selfPosition.x}, {selfPosition.y})
          </p>
        </header>
        <WorldCanvas
          world={WORLD}
          terrain={terrain}
          players={players}
          selectedPlayerId={selectedPlayerId}
          onPlayerClick={(player) => setSelectedPlayerId(player && !player.isSelf ? player.id : null)}
        />
      </section>
      <PlayerInfoPanel selfPlayer={selfPlayer} inspectedPlayer={selectedPlayer} />
    </main>
  )
}
