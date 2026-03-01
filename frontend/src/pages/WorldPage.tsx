import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { PlayerInfoPanel } from '../components/world/PlayerInfoPanel'
import { WorldCanvas } from '../components/world/WorldCanvas'
import { createDevBattle } from '../lib/battleApi'
import { generateTerrain } from '../lib/worldLogic'
import {
  WorldSocketApi,
  defaultWorldSocketURL,
  type SnapshotPlayer,
  type WorldMapState,
} from '../lib/worldSocketApi'
import '../styles/world.css'
import type { TerrainTile, WorldConfig, WorldPlayer } from '../types/world'

const FALLBACK_WORLD: WorldConfig = {
  width: 40,
  height: 24,
  tileSize: 28,
}

const RENDER_TILE_SIZE = 28
const BATTLE_PROXIMITY_TILES = 2

function mapCharToTileType(ch: string): TerrainTile['type'] {
  if (ch === '#') return 'tree'
  if (ch === '~') return 'water'
  if (ch === '.') return 'path'
  if (ch === 'G') return 'tall_grass'
  if (ch === 'H') return 'path'
  if (ch === 'D') return 'path'
  if (ch === 'S') return 'path'
  return 'grass'
}

type DevParticipant = {
  id: string
  username: string
  elo: number
  avatarUrl: string
  color: string
}

const DEV_PARTICIPANTS: DevParticipant[] = [
  {
    id: '11111111-1111-1111-1111-111111111111',
    username: 'kelvin_dev',
    elo: 1200,
    avatarUrl: '/avatars/kelvin.png',
    color: '#22d3ee',
  },
  {
    id: '22222222-2222-2222-2222-222222222222',
    username: 'andy_dev',
    elo: 1200,
    avatarUrl: '/avatars/andy.png',
    color: '#fb7185',
  },
]

const DEFAULT_ELO = 1200
const DEFAULT_AVATAR = '/avatars/placeholder.png'

type PresenceState = 'connecting' | 'connected' | 'closed'

const DEV_PROFILE_BY_ID = new Map(DEV_PARTICIPANTS.map((participant) => [participant.id, participant]))

export function WorldPage() {
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()

  const requestedUserId = searchParams.get('userId') ?? ''
  const requestedPlayerId = useMemo(() => requestedUserId.trim(), [requestedUserId])
  const worldWSURL = useMemo(() => defaultWorldSocketURL(), [])

  const [presence, setPresence] = useState<PresenceState>('connecting')
  const [worldError, setWorldError] = useState<string | null>(null)
  const [worldId, setWorldId] = useState<string>('')
  const [worldTick, setWorldTick] = useState<number>(0)
  const [worldMap, setWorldMap] = useState<WorldMapState | null>(null)
  const [snapshotPlayers, setSnapshotPlayers] = useState<SnapshotPlayer[]>([])
  const [selfPlayerId, setSelfPlayerId] = useState<string | null>(null)
  const [selectedPlayerId, setSelectedPlayerId] = useState<string | null>(null)
  const [isCreatingBattle, setIsCreatingBattle] = useState(false)
  const [battleError, setBattleError] = useState<string | null>(null)

  const world = useMemo<WorldConfig>(() => {
    if (!worldMap) {
      return FALLBACK_WORLD
    }
    return {
      width: worldMap.width,
      height: worldMap.height,
      tileSize: RENDER_TILE_SIZE,
    }
  }, [worldMap])

  const terrain = useMemo<TerrainTile[]>(() => {
    if (!worldMap) {
      return generateTerrain(FALLBACK_WORLD)
    }
    if (Array.isArray(worldMap.rows) && worldMap.rows.length === worldMap.height) {
      const tiles: TerrainTile[] = []
      for (let y = 0; y < worldMap.height; y += 1) {
        const row = worldMap.rows[y] ?? ''
        for (let x = 0; x < worldMap.width; x += 1) {
          const ch = x < row.length ? row[x] : '#'
          tiles.push({ x, y, type: mapCharToTileType(ch) })
        }
      }
      return tiles
    }
    const tiles: TerrainTile[] = []
    for (let y = 0; y < worldMap.height; y += 1) {
      for (let x = 0; x < worldMap.width; x += 1) {
        const index = y * worldMap.width + x
        const walkable = Boolean(worldMap.walkable[index])
        tiles.push({ x, y, type: walkable ? 'grass' : 'tree' })
      }
    }
    return tiles
  }, [worldMap])

  const mapText = useMemo(() => {
    if (!worldMap) {
      return null
    }
    if (typeof worldMap.text === 'string' && worldMap.text.length > 0) {
      return worldMap.text
    }
    if (!Array.isArray(worldMap.rows) || worldMap.rows.length !== worldMap.height) {
      return null
    }
    return `${worldMap.width}\n${worldMap.height}\n${worldMap.tileSize}\n${worldMap.rows.join('\n')}\n`
  }, [worldMap])

  const serverTileSize = worldMap?.tileSize ?? 1
  const players = useMemo<WorldPlayer[]>(() => {
    return snapshotPlayers.map((playerState) => {
      const profile = resolveDisplayProfile(playerState.id)
      const renderPosition =
        serverTileSize > 0
          ? {
              x: playerState.pos.x / serverTileSize - 0.5,
              y: playerState.pos.y / serverTileSize - 0.5,
            }
          : playerState.tile
      return {
        id: playerState.id,
        username: profile.username,
        elo: profile.elo,
        avatarUrl: profile.avatarUrl,
        color: profile.color,
        position: playerState.tile,
        renderPosition,
        isSelf: selfPlayerId !== null && playerState.id === selfPlayerId,
      }
    })
  }, [selfPlayerId, serverTileSize, snapshotPlayers])

  useEffect(() => {
    if (!selectedPlayerId) {
      return
    }
    const selectedStillExists = players.some((player) => player.id === selectedPlayerId && !player.isSelf)
    if (!selectedStillExists) {
      setSelectedPlayerId(null)
    }
  }, [players, selectedPlayerId])

  useEffect(() => {
    setPresence('connecting')
    setWorldError(null)
    setWorldId('')
    setWorldTick(0)
    setWorldMap(null)
    setSnapshotPlayers([])
    setSelfPlayerId(null)
    setSelectedPlayerId(null)
    setBattleError(null)
    setIsCreatingBattle(false)

    const api = new WorldSocketApi(worldWSURL)
    let joined = false
    const removeKeyboard = api.bindKeyboardInput(window)
    const unsubscribe = api.subscribe((event) => {
      switch (event.type) {
        case 'open':
          setPresence('connecting')
          return
        case 'closed':
          setPresence('closed')
          return
        case 'error':
          if (event.error.includes('player already exists') && !joined && requestedPlayerId.length > 0) {
            api.addPlayer()
          }
          setWorldError(event.error)
          return
        case 'connected':
          setPresence('connected')
          setWorldId(event.worldId)
          if (event.map) {
            setWorldMap(event.map)
          }
          if (requestedPlayerId.length > 0) {
            api.addPlayer({ playerId: requestedPlayerId })
          } else {
            api.addPlayer()
          }
          return
        case 'player_added':
          joined = true
          setSelfPlayerId(event.playerId)
          if (event.map) {
            setWorldMap(event.map)
          }
          const addedPlayer = event.player
          if (addedPlayer) {
            setSnapshotPlayers((prev) => upsertSnapshotPlayer(prev, addedPlayer))
          }
          return
        case 'player_disconnected':
          setSelfPlayerId(null)
          return
        case 'world_tick':
          setWorldTick(event.tick)
          if (event.map) {
            setWorldMap(event.map)
          }
          if (event.snapshot) {
            setSnapshotPlayers(event.snapshot.players)
          }
          return
      }
    })

    api.connect()

    return () => {
      unsubscribe()
      removeKeyboard()
      api.disconnect()
    }
  }, [requestedPlayerId, worldWSURL])

  const selfPlayer = useMemo(() => {
    if (!selfPlayerId) {
      return null
    }
    return players.find((player) => player.id === selfPlayerId) ?? null
  }, [players, selfPlayerId])

  const selectedPlayer = selectedPlayerId
    ? players.find((player) => player.id === selectedPlayerId && !player.isSelf) ?? null
    : null

  const nearbyPlayer = useMemo(() => {
    if (!selfPlayer) {
      return null
    }
    let nearest: { player: WorldPlayer; distance: number } | null = null
    for (const player of players) {
      if (player.isSelf) {
        continue
      }
      const distance = Math.hypot(selfPlayer.position.x - player.position.x, selfPlayer.position.y - player.position.y)
      if (distance > BATTLE_PROXIMITY_TILES) {
        continue
      }
      if (!nearest || distance < nearest.distance) {
        nearest = { player, distance }
      }
    }
    return nearest?.player ?? null
  }, [players, selfPlayer])

  const handleInviteToBattle = () => {
    if (!selfPlayer || !nearbyPlayer || isCreatingBattle) {
      return
    }
    setIsCreatingBattle(true)
    setBattleError(null)

    createDevBattle(selfPlayer.id, nearbyPlayer.id)
      .then((result) => {
        navigate(`/battle/${result.battleId}?userId=${encodeURIComponent(selfPlayer.id)}`)
      })
      .catch((error) => {
        setBattleError(error instanceof Error ? error.message : 'Failed to initialize battle')
      })
      .finally(() => {
        setIsCreatingBattle(false)
      })
  }

  return (
    <main className="world-layout">
      <section className="world-main">
        <header className="world-header">
          <h1>CS Term Fighter World</h1>
          <p>
            Backend-authoritative navigation (WASD/arrows). Connection: <strong>{presence}</strong>
            {worldId ? (
              <>
                {' '}
                | World: <code>{worldId}</code>
              </>
            ) : null}
            {' '}| Tick: {worldTick}
          </p>
          <p>
            Current player:{' '}
            <code>{(selfPlayer?.id ?? requestedPlayerId) || '(auto-assigned by server)'}</code>
            {selfPlayer ? (
              <>
                {' '}| Position: ({selfPlayer.position.x}, {selfPlayer.position.y})
              </>
            ) : null}
          </p>
          <p>World websocket: <code>{worldWSURL}</code></p>
          {mapText ? (
            <details className="world-map-text">
              <summary>Server map.txt payload</summary>
              <pre>{mapText}</pre>
            </details>
          ) : null}
          {worldError ? <p className="player-panel-muted">World connection error: {worldError}</p> : null}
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
          world={world}
          terrain={terrain}
          players={players}
          selectedPlayerId={selectedPlayerId}
          onPlayerClick={(player) => setSelectedPlayerId(player && !player.isSelf ? player.id : null)}
        />
      </section>
      {selfPlayer ? (
        <PlayerInfoPanel
          selfPlayer={selfPlayer}
          inspectedPlayer={selectedPlayer}
          proximityTarget={nearbyPlayer}
          isCreatingBattle={isCreatingBattle}
          onInviteToBattle={handleInviteToBattle}
        />
      ) : (
        <aside className="player-panel">
          <h2>Your Player</h2>
          <p className="player-panel-muted">Waiting for player join confirmation from world server...</p>
        </aside>
      )}
    </main>
  )
}

function upsertSnapshotPlayer(players: SnapshotPlayer[], player: SnapshotPlayer): SnapshotPlayer[] {
  const next = players.filter((entry) => entry.id !== player.id)
  next.push(player)
  return next
}

function resolveDisplayProfile(id: string): DevParticipant {
  const known = DEV_PROFILE_BY_ID.get(id)
  if (known) {
    return known
  }

  return {
    id,
    username: shortNameFromID(id),
    elo: DEFAULT_ELO,
    avatarUrl: DEFAULT_AVATAR,
    color: colorFromID(id),
  }
}

function shortNameFromID(id: string): string {
  if (id.length === 0) {
    return 'guest'
  }
  if (id.length <= 10) {
    return id
  }
  return `${id.slice(0, 8)}...`
}

function colorFromID(id: string): string {
  let hash = 0
  for (let i = 0; i < id.length; i += 1) {
    hash = (hash * 31 + id.charCodeAt(i)) >>> 0
  }
  const hue = hash % 360
  return `hsl(${hue}, 70%, 60%)`
}
