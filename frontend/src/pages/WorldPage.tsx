import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { PlayerInfoPanel } from '../components/world/PlayerInfoPanel'
import { WorldCanvas } from '../components/world/WorldCanvas'
import { createDevBattle } from '../lib/battleApi'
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
  width: 40,
  height: 24,
  tileSize: 28,
}

const REPEAT_DELAY_MS = 80
const BATTLE_PROXIMITY_TILES = 2

type DevParticipant = {
  id: string
  username: string
  elo: number
  avatarUrl: string
  color: string
  spawn: GridPosition
}

const DEV_PARTICIPANTS: DevParticipant[] = [
  {
    id: '11111111-1111-1111-1111-111111111111',
    username: 'kelvin_dev',
    elo: 1200,
    avatarUrl: '/avatars/kelvin.png',
    color: '#22d3ee',
    spawn: { x: 4, y: 11 },
  },
  {
    id: '22222222-2222-2222-2222-222222222222',
    username: 'andy_dev',
    elo: 1200,
    avatarUrl: '/avatars/andy.png',
    color: '#fb7185',
    spawn: { x: 20, y: 10 },
  },
]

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

export function WorldPage() {
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()

  const requestedUserID = searchParams.get('userId') ?? ''
  const selfProfile = useMemo(
    () => DEV_PARTICIPANTS.find((participant) => participant.id === requestedUserID) ?? DEV_PARTICIPANTS[0],
    [requestedUserID],
  )

  const remoteProfiles = useMemo(
    () => DEV_PARTICIPANTS.filter((participant) => participant.id !== selfProfile.id),
    [selfProfile.id],
  )

  const [selfPosition, setSelfPosition] = useState<GridPosition>(selfProfile.spawn)
  const [selfRenderPosition, setSelfRenderPosition] = useState<GridPosition>(selfProfile.spawn)
  const [selectedPlayerId, setSelectedPlayerId] = useState<string | null>(null)
  const [isCreatingBattle, setIsCreatingBattle] = useState(false)
  const [battleError, setBattleError] = useState<string | null>(null)

  const selfPositionRef = useRef<GridPosition>(selfProfile.spawn)
  const selfRenderPositionRef = useRef<GridPosition>(selfProfile.spawn)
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

  const remotePlayers = useMemo<WorldPlayer[]>(() => {
    return remoteProfiles.map((profile) => ({
      id: profile.id,
      username: profile.username,
      elo: profile.elo,
      avatarUrl: profile.avatarUrl,
      color: profile.color,
      position: profile.spawn,
    }))
  }, [remoteProfiles])

  const occupiedTiles = useMemo(() => {
    return new Set(remotePlayers.map((player) => tileKey(player.position)))
  }, [remotePlayers])

  useEffect(() => {
    setSelfPosition(selfProfile.spawn)
    setSelfRenderPosition(selfProfile.spawn)
    selfPositionRef.current = selfProfile.spawn
    selfRenderPositionRef.current = selfProfile.spawn
    setSelectedPlayerId(null)
    setBattleError(null)
    setIsCreatingBattle(false)
  }, [selfProfile])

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
        id: selfProfile.id,
        username: selfProfile.username,
        elo: selfProfile.elo,
        avatarUrl: selfProfile.avatarUrl,
        color: selfProfile.color,
        position: selfPosition,
        renderPosition: selfRenderPosition,
        isSelf: true,
      },
      ...remotePlayers,
    ]
  }, [selfPosition, selfRenderPosition, selfProfile, remotePlayers])

  const selectedPlayer = selectedPlayerId
    ? players.find((player) => player.id === selectedPlayerId && !player.isSelf) ?? null
    : null
  const selfPlayer = players.find((player) => player.isSelf) ?? null

  const nearbyPlayer = useMemo(() => {
    let nearest: { player: WorldPlayer; distance: number } | null = null
    for (const player of players) {
      if (player.isSelf) {
        continue
      }
      const distance = Math.hypot(selfPosition.x - player.position.x, selfPosition.y - player.position.y)
      if (distance > BATTLE_PROXIMITY_TILES) {
        continue
      }
      if (!nearest || distance < nearest.distance) {
        nearest = { player, distance }
      }
    }
    return nearest?.player ?? null
  }, [players, selfPosition.x, selfPosition.y])

  const handleInviteToBattle = () => {
    if (!nearbyPlayer || isCreatingBattle) {
      return
    }
    setIsCreatingBattle(true)
    setBattleError(null)

    createDevBattle(selfProfile.id, nearbyPlayer.id)
      .then((result) => {
        navigate(`/battle/${result.battleId}?userId=${encodeURIComponent(selfProfile.id)}`)
      })
      .catch((error) => {
        setBattleError(error instanceof Error ? error.message : 'Failed to initialize battle')
      })
      .finally(() => {
        setIsCreatingBattle(false)
      })
  }

  if (!selfPlayer) {
    return null
  }

  return (
    <main className="world-layout">
      <section className="world-main">
        <header className="world-header">
          <h1>CS Term Fighter World</h1>
          <p>
            Invite-based proximity mode. Move with WASD/arrows. Position: ({selfPosition.x}, {selfPosition.y})
          </p>
          <p>
            Current player: <code>{selfProfile.id}</code>
          </p>
          {nearbyPlayer ? (
            <p>
              Nearby opponent detected: <strong>{nearbyPlayer.username}</strong> ({nearbyPlayer.id})
            </p>
          ) : (
            <p>No opponent in battle range (within {BATTLE_PROXIMITY_TILES} tiles).</p>
          )}
          {battleError ? <p className="player-panel-muted">Battle init error: {battleError}</p> : null}
        </header>
        <WorldCanvas
          world={WORLD}
          terrain={terrain}
          players={players}
          selectedPlayerId={selectedPlayerId}
          onPlayerClick={(player) => setSelectedPlayerId(player && !player.isSelf ? player.id : null)}
        />
      </section>
      <PlayerInfoPanel
        selfPlayer={selfPlayer}
        inspectedPlayer={selectedPlayer}
        proximityTarget={nearbyPlayer}
        isCreatingBattle={isCreatingBattle}
        onInviteToBattle={handleInviteToBattle}
      />
    </main>
  )
}
