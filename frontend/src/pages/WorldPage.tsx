import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { InventoryPanel } from '../components/world/InventoryDrawer'
import { PlayerInfoPanel } from '../components/world/PlayerInfoPanel'
import { WorldCanvas } from '../components/world/WorldCanvas'
import cppIcon from '../assets/terms/c++.png'
import backgroundMusic from '../assets/backgroundmusic.mp3'
import chatgptIcon from '../assets/terms/chatgpt.png'
import dockerIcon from '../assets/terms/docker.png'
import gitIcon from '../assets/terms/git.png'
import javaIcon from '../assets/terms/java.png'
import pythonIcon from '../assets/terms/python.png'
import reactIcon from '../assets/terms/react.png'
import recursionIcon from '../assets/terms/recursion.png'
import { createDevBattle } from '../lib/battleApi'
import { generateTerrain } from '../lib/worldLogic'
import {
  WorldSocketApi,
  defaultWorldSocketURL,
  type SnapshotPlayer,
  type WorldMapState,
} from '../lib/worldSocketApi'
import '../styles/world.css'
<<<<<<< HEAD
import type { OwnedTermInventoryEntry } from '../types/inventory'
import type { GridPosition, TileType, WorldConfig, WorldPlayer } from '../types/world'

const WORLD: WorldConfig = {
  width: 351,
  height: 210,
=======
import type { TerrainTile, WorldConfig, WorldPlayer } from '../types/world'

const FALLBACK_WORLD: WorldConfig = {
  width: 40,
  height: 24,
>>>>>>> d88b401ac60dbb5d51bc7315cb8cd3cfa5c27b1b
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

const MOCK_OWNED_TERMS: OwnedTermInventoryEntry[] = [
  {
    id: 'owned-1',
    userId: 'you',
    termDefinitionId: 'def-python',
    termKey: 'python',
    name: 'Python',
    rarity: 'COMMON',
    nickname: 'Pyra',
    level: 12,
    xp: 430,
    currentHp: 38,
    maxHp: 45,
    power: 31,
    moves: ['Indent Strike', 'Snake Coil', 'Lambda Pulse'],
    iconPath: pythonIcon,
  },
  {
    id: 'owned-2',
    userId: 'you',
    termDefinitionId: 'def-git',
    termKey: 'git',
    name: 'Git',
    rarity: 'RARE',
    level: 18,
    xp: 980,
    currentHp: 54,
    maxHp: 60,
    power: 47,
    moves: ['Branch Slash', 'Rebase Wave', 'Cherry-Pick'],
    iconPath: gitIcon,
  },
  {
    id: 'owned-3',
    userId: 'you',
    termDefinitionId: 'def-docker',
    termKey: 'docker',
    name: 'Docker',
    rarity: 'RARE',
    level: 22,
    xp: 1470,
    currentHp: 69,
    maxHp: 79,
    power: 52,
    moves: ['Container Crush', 'Image Pull', 'Compose Guard'],
    iconPath: dockerIcon,
  },
  {
    id: 'owned-4',
    userId: 'you',
    termDefinitionId: 'def-chatgpt',
    termKey: 'chatgpt',
    name: 'ChatGPT',
    rarity: 'LEGENDARY',
    level: 27,
    xp: 2400,
    currentHp: 84,
    maxHp: 92,
    power: 67,
    moves: ['Prompt Burst', 'Context Guard', 'Token Nova'],
    iconPath: chatgptIcon,
  },
  {
    id: 'owned-5',
    userId: 'you',
    termDefinitionId: 'def-cpp',
    termKey: 'c++',
    name: 'C++',
    rarity: 'COMMON',
    level: 15,
    xp: 612,
    currentHp: 42,
    maxHp: 52,
    power: 36,
    moves: ['Pointer Pierce', 'Template Burst', 'Memory Wall'],
    iconPath: cppIcon,
  },
  {
    id: 'owned-6',
    userId: 'you',
    termDefinitionId: 'def-java',
    termKey: 'java',
    name: 'Java',
    rarity: 'COMMON',
    level: 14,
    xp: 560,
    currentHp: 39,
    maxHp: 50,
    power: 34,
    moves: ['JVM Beam', 'Bytecode Break', 'Spring Shield'],
    iconPath: javaIcon,
  },
  {
    id: 'owned-7',
    userId: 'you',
    termDefinitionId: 'def-react',
    termKey: 'react',
    name: 'React',
    rarity: 'RARE',
    level: 19,
    xp: 1210,
    currentHp: 51,
    maxHp: 63,
    power: 45,
    moves: ['Hook Spin', 'State Surge', 'Virtual Shot'],
    iconPath: reactIcon,
  },
  {
    id: 'owned-8',
    userId: 'you',
    termDefinitionId: 'def-recursion',
    termKey: 'recursion',
    name: 'Recursion',
    rarity: 'LEGENDARY',
    nickname: 'Loopback',
    level: 29,
    xp: 2780,
    currentHp: 90,
    maxHp: 96,
    power: 71,
    moves: ['Base Case', 'Call Stack', 'Infinite Echo'],
    iconPath: recursionIcon,
  },
]

export function WorldPage() {
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()

  const requestedUserId = searchParams.get('userId') ?? ''
  const requestedPlayerId = useMemo(() => requestedUserId.trim(), [requestedUserId])
  const worldWSURL = useMemo(() => {
    const baseURL = defaultWorldSocketURL()
    if (requestedPlayerId.length === 0) {
      return baseURL
    }

    const separator = baseURL.includes('?') ? '&' : '?'
    return `${baseURL}${separator}playerId=${encodeURIComponent(requestedPlayerId)}`
  }, [requestedPlayerId])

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
  const [musicVolume, setMusicVolume] = useState(0.45)
  const [musicMuted, setMusicMuted] = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)

<<<<<<< HEAD
  const musicRef = useRef<HTMLAudioElement | null>(null)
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
=======
  const world = useMemo<WorldConfig>(() => {
    if (!worldMap) {
      return FALLBACK_WORLD
>>>>>>> d88b401ac60dbb5d51bc7315cb8cd3cfa5c27b1b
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

  const players = useMemo<WorldPlayer[]>(() => {
    return snapshotPlayers.map((playerState) => {
      const profile = resolveDisplayProfile(playerState.id)
      return {
        id: playerState.id,
        username: profile.username,
        elo: profile.elo,
        avatarUrl: profile.avatarUrl,
        color: profile.color,
        position: playerState.tile,
        renderPosition: playerState.tile,
        isSelf: selfPlayerId !== null && playerState.id === selfPlayerId,
      }
    })
  }, [selfPlayerId, snapshotPlayers])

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

<<<<<<< HEAD
  useEffect(() => {
    selfPositionRef.current = selfPosition
  }, [selfPosition])

  useEffect(() => {
    selfRenderPositionRef.current = selfRenderPosition
  }, [selfRenderPosition])

  useEffect(() => {
    const music = new Audio(backgroundMusic)
    music.loop = true
    music.preload = 'auto'
    musicRef.current = music

    const startPlayback = () => {
      void music.play().catch(() => {})
    }

    startPlayback()
    window.addEventListener('pointerdown', startPlayback, { once: true })
    window.addEventListener('keydown', startPlayback, { once: true })

    return () => {
      window.removeEventListener('pointerdown', startPlayback)
      window.removeEventListener('keydown', startPlayback)
      music.pause()
      musicRef.current = null
    }
  }, [])

  useEffect(() => {
    const music = musicRef.current
    if (!music) {
      return
    }
    music.muted = musicMuted
    music.volume = Math.max(0, Math.min(musicVolume, 1))
    if (!musicMuted) {
      void music.play().catch(() => {})
    }
  }, [musicMuted, musicVolume])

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
=======
    const api = new WorldSocketApi(worldWSURL)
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
          setWorldError(event.error)
          return
        case 'connected':
          setPresence('connected')
          setWorldId(event.worldId)
          if (event.map) {
            setWorldMap(event.map)
          }
          return
        case 'player_added':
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
>>>>>>> d88b401ac60dbb5d51bc7315cb8cd3cfa5c27b1b

    return () => {
      unsubscribe()
      removeKeyboard()
      api.disconnect()
    }
  }, [worldWSURL])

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
<<<<<<< HEAD
          <p>Move with WASD or arrows.</p>
=======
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
>>>>>>> d88b401ac60dbb5d51bc7315cb8cd3cfa5c27b1b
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
              Nearby opponent detected: <strong>{nearbyPlayer.username}</strong>
            </p>
          ) : (
            <p>No opponent in battle range (within {BATTLE_PROXIMITY_TILES} tiles).</p>
          )}
          {battleError ? <p className="player-panel-muted">Battle init error: {battleError}</p> : null}
        </header>
<<<<<<< HEAD
        <div className="world-canvas-shell">
          <WorldCanvas
            world={WORLD}
            terrain={terrain}
            players={players}
            selectedPlayerId={selectedPlayerId}
            onPlayerClick={(player) => setSelectedPlayerId(player && !player.isSelf ? player.id : null)}
          />
        </div>
      </section>

      <aside className="world-sidebar">
        <div className="world-sidebar-top">
          <PlayerInfoPanel
            selfPlayer={selfPlayer}
            inspectedPlayer={selectedPlayer}
            proximityTarget={nearbyPlayer}
            isCreatingBattle={isCreatingBattle}
            onInviteToBattle={handleInviteToBattle}
            world={WORLD}
            terrain={terrain}
          />
        </div>
        <div className="world-sidebar-bottom">
          <InventoryPanel terms={MOCK_OWNED_TERMS} />
        </div>
      </aside>

      <button className="settings-fab" onClick={() => setSettingsOpen(true)} aria-label="Open settings">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M10 2h4l.6 2.3a8 8 0 0 1 1.8.8L18.5 4 21 6.5l-1.1 2.1a8 8 0 0 1 .8 1.8L23 11v4l-2.3.6a8 8 0 0 1-.8 1.8L21 19.5 18.5 22l-2.1-1.1a8 8 0 0 1-1.8.8L14 24h-4l-.6-2.3a8 8 0 0 1-1.8-.8L5.5 22 3 19.5l1.1-2.1a8 8 0 0 1-.8-1.8L1 15v-4l2.3-.6a8 8 0 0 1 .8-1.8L3 6.5 5.5 4l2.1 1.1a8 8 0 0 1 1.8-.8L10 2Zm2 6.2a3.8 3.8 0 1 0 0 7.6 3.8 3.8 0 0 0 0-7.6Z" />
        </svg>
      </button>
      {settingsOpen ? (
        <div className="settings-menu" role="dialog" aria-modal="false" aria-label="Audio settings">
          <button className="settings-close" onClick={() => setSettingsOpen(false)} aria-label="Close settings">
            X
          </button>
          <h3>Music</h3>
          <div className="settings-row">
            <button
              className="speaker-toggle"
              onClick={() => setMusicMuted((value) => !value)}
              aria-label={musicMuted ? 'Unmute audio' : 'Mute audio'}
            >
              <svg viewBox="0 0 28 28" aria-hidden="true">
                <path d="M3 11h6l6-5v16l-6-5H3z" />
                {!musicMuted ? (
                  <>
                    <path d="M18 10c2 1.4 3.2 3.3 3.2 5.4S20 19.3 18 20.7" />
                    <path d="M21 7.8c2.8 2 4.5 4.7 4.5 7.6S23.8 21 21 23" />
                  </>
                ) : (
                  <>
                    <circle className="mute-ring" cx="21" cy="21" r="6" />
                    <path className="mute-slash" d="M17.2 17.2 24.8 24.8" />
                  </>
                )}
              </svg>
            </button>
            <span>{musicMuted ? 'Muted' : 'Sound On'}</span>
          </div>
          <label className="settings-row settings-volume-row">
            <span>Volume</span>
            <input
              type="range"
              min={0}
              max={100}
              value={Math.round(musicVolume * 100)}
              onChange={(event) => setMusicVolume(Number(event.target.value) / 100)}
            />
          </label>
        </div>
      ) : null}
=======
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
>>>>>>> d88b401ac60dbb5d51bc7315cb8cd3cfa5c27b1b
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
