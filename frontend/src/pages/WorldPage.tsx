import { useEffect, useMemo, useRef, useState } from 'react'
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
import {
  clampPosition,
  generateTerrain,
  getStepDurationMs,
  isWalkable,
  tileKey,
} from '../lib/worldLogic'
import '../styles/world.css'
import type { OwnedTermInventoryEntry } from '../types/inventory'
import type { GridPosition, TileType, WorldConfig, WorldPlayer } from '../types/world'

const WORLD: WorldConfig = {
  width: 351,
  height: 210,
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
  const [musicVolume, setMusicVolume] = useState(0.45)
  const [musicMuted, setMusicMuted] = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)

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
          <p>Move with WASD or arrows.</p>
          <p>
            Current player: <code>{selfProfile.id}</code>
          </p>
          {nearbyPlayer ? (
            <p>
              Nearby opponent detected: <strong>{nearbyPlayer.username}</strong>
            </p>
          ) : (
            <p>No opponent in battle range (within {BATTLE_PROXIMITY_TILES} tiles).</p>
          )}
          {battleError ? <p className="player-panel-muted">Battle init error: {battleError}</p> : null}
        </header>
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
    </main>
  )
}
