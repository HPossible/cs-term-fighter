import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { InventoryPanel } from '../components/world/InventoryDrawer'
import { PlayerInfoPanel } from '../components/world/PlayerInfoPanel'
import { WorldCanvas } from '../components/world/WorldCanvas'
import backgroundMusic from '../assets/backgroundmusic.mp3'
import { useAudioSettings } from '../lib/audioSettingsHooks'
import { useAuth } from '../lib/authHooks'
import { createDevWildBattle, getDevBattleUsers,  getInventory, type DevBattleUser } from '../lib/battleApi'
import { readTransitionToken, usePageTransition } from '../lib/pageTransitionHooks'
import { generateTerrain } from '../lib/worldLogic'
import { resolveTermImageUrl } from '../lib/termImage'
import {
  WorldSocketApi,
  defaultWorldSocketURL,
  type SnapshotPlayer,
  type WorldMapState,
} from '../lib/worldSocketApi'
import type { OwnedTermInventoryEntry } from '../types/inventory'
import type { TerrainTile, WorldConfig, WorldEncounter, WorldPlayer } from '../types/world'
import '../styles/world.css'

const FALLBACK_WORLD: WorldConfig = {
  width: 40,
  height: 24,
  tileSize: 28,
}

const RENDER_TILE_SIZE = 28
const BATTLE_PROXIMITY_TILES = 2

type DisplayProfile = {
  id: string
  username: string
  elo: number
  avatarUrl: string
  color: string
}

type IncomingBattleInvite = {
  inviteId: string
  fromPlayerId: string
  expiresAt?: string
}

type OutgoingBattleInvite = {
  inviteId: string
  toPlayerId: string
  expiresAt?: string
}

function mapCharToTileType(ch: string, x: number, y: number): TerrainTile['type'] {
  if (ch === '#') {
    return (x * 13 + y * 7) % 5 === 0 ? 'rock' : 'tree'
  }
  if (ch === '~') return 'water'
  if (ch === '.') return 'path'
  if (ch === 'G') return 'tall_grass'
  if (ch === 'H') return 'bridge'
  if (ch === 'D') return 'path'
  if (ch === 'S') return 'path'
  return 'grass'
}

const DEFAULT_ELO = 1200
const DEFAULT_AVATAR = '/avatars/placeholder.png'
const BATTLE_ROUTE_FALLBACK_MS = 300
type PresenceState = 'connecting' | 'connected' | 'closed'
const UUID_LIKE_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i



export function WorldPage() {
  const location = useLocation()
  const navigate = useNavigate()
  const { user, logout } = useAuth()
  const { beginCover, markRouteReady, abortTransition, isTransitioning } = usePageTransition()
  const transitionToken = useMemo(() => readTransitionToken(location.state), [location.state])

  const requestedPlayerId = useMemo(() => user?.userId?.trim() ?? '', [user?.userId])
  const worldWSURL = useMemo(() => {
    const baseURL = defaultWorldSocketURL()
    if (requestedPlayerId.length === 0) return baseURL
    const separator = baseURL.includes('?') ? '&' : '?'
    return `${baseURL}${separator}playerId=${encodeURIComponent(requestedPlayerId)}`
  }, [requestedPlayerId])

  const [presence, setPresence] = useState<PresenceState>('connecting')
  const [worldError, setWorldError] = useState<string | null>(null)
  const [worldId, setWorldId] = useState<string>('')
  const [worldTick, setWorldTick] = useState<number>(0)
  const [worldMap, setWorldMap] = useState<WorldMapState | null>(null)
  const [snapshotPlayers, setSnapshotPlayers] = useState<SnapshotPlayer[]>([])
  const [encounters, setEncounters] = useState<WorldEncounter[]>([])
  const [selfPlayerId, setSelfPlayerId] = useState<string | null>(null)
  const [selectedPlayerId, setSelectedPlayerId] = useState<string | null>(null)
  const [incomingInvite, setIncomingInvite] = useState<IncomingBattleInvite | null>(null)
  const [outgoingInvite, setOutgoingInvite] = useState<OutgoingBattleInvite | null>(null)
  const [isRespondingInvite, setIsRespondingInvite] = useState(false)
  const [isCreatingWildBattle, setIsCreatingWildBattle] = useState(false)
  const [battleError, setBattleError] = useState<string | null>(null)
  const [devBattleUsers, setDevBattleUsers] = useState<DevBattleUser[]>([])
  const [devBattleUsersError, setDevBattleUsersError] = useState<string | null>(null)
  const [ownedTerms, setOwnedTerms] = useState<OwnedTermInventoryEntry[]>([])
  const [selectedBattleTermIDs, setSelectedBattleTermIDs] = useState<string[]>([])
  const [termSelectionError, setTermSelectionError] = useState<string | null>(null)
  const acceptedBattleTransitionRef = useRef<string | null>(null)
  const worldApiRef = useRef<WorldSocketApi | null>(null)
  const selfPlayerIdRef = useRef<string | null>(null)
  const battleRouteFallbackTimerRef = useRef<number | null>(null)

  const navigateToBattleRoute = useCallback(
    (battleId: string, transitionToken: string | null = null) => {
      const safeBattleId = battleId.trim()
      if (safeBattleId.length === 0) {
        throw new Error('Battle creation returned an empty battle id.')
      }

      const targetPath = `/battle/${encodeURIComponent(safeBattleId)}`
      if (transitionToken) {
        navigate(targetPath, {
          state: { transitionToken },
        })
      } else {
        navigate(targetPath)
      }

      if (battleRouteFallbackTimerRef.current != null) {
        window.clearTimeout(battleRouteFallbackTimerRef.current)
      }
      battleRouteFallbackTimerRef.current = window.setTimeout(() => {
        battleRouteFallbackTimerRef.current = null
        if (window.location.pathname === '/world') {
          window.location.assign(targetPath)
        }
      }, BATTLE_ROUTE_FALLBACK_MS)
    },
    [navigate],
  )

  useEffect(() => {
    return () => {
      if (battleRouteFallbackTimerRef.current != null) {
        window.clearTimeout(battleRouteFallbackTimerRef.current)
      }
    }
  }, [])

  const transitionToAcceptedBattle = useCallback(
    async (battleId: string) => {
      const transitionKey = battleId
      if (acceptedBattleTransitionRef.current === transitionKey) {
        return
      }
      acceptedBattleTransitionRef.current = transitionKey

      let token: string | null = null
      try {
        try {
          token = await beginCover('Preparing battle...')
        } catch {
          token = null
        }

        navigateToBattleRoute(battleId, token)
      } catch (error) {
        if (token) {
          abortTransition(token)
        }
        setBattleError(error instanceof Error ? error.message : 'Failed to initialize battle')
      } finally {
        if (acceptedBattleTransitionRef.current === transitionKey) {
          acceptedBattleTransitionRef.current = null
        }
      }
    },
    [abortTransition, beginCover, navigateToBattleRoute],
  )

  const { muted: musicMuted, volume: musicVolume, setMuted: setMusicMuted, setVolume: setMusicVolume } = useAudioSettings()
  const [settingsOpen, setSettingsOpen] = useState(false)
  const musicRef = useRef<HTMLAudioElement | null>(null)

  const world = useMemo<WorldConfig>(() => {
    if (!worldMap) return FALLBACK_WORLD
    return { width: worldMap.width, height: worldMap.height, tileSize: RENDER_TILE_SIZE }
  }, [worldMap])

  const terrain = useMemo<TerrainTile[]>(() => {
    if (!worldMap) return generateTerrain(FALLBACK_WORLD)

    if (Array.isArray(worldMap.rows) && worldMap.rows.length === worldMap.height) {
      const tiles: TerrainTile[] = []
      for (let y = 0; y < worldMap.height; y += 1) {
        const row = worldMap.rows[y] ?? ''
        for (let x = 0; x < worldMap.width; x += 1) {
          const ch = x < row.length ? row[x] : '#'
          tiles.push({ x, y, type: mapCharToTileType(ch, x, y) })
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
    if (!worldMap) return null
    if (typeof worldMap.text === 'string' && worldMap.text.length > 0) return worldMap.text
    if (!Array.isArray(worldMap.rows) || worldMap.rows.length !== worldMap.height) return null
    return `${worldMap.width}\n${worldMap.height}\n${worldMap.tileSize}\n${worldMap.rows.join('\n')}\n`
  }, [worldMap])

  const devBattleUserByID = useMemo(() => {
    return new Map(devBattleUsers.map((user) => [user.userId, user]))
  }, [devBattleUsers])

  const battleEligibleIDs = useMemo(() => {
    return new Set(devBattleUsers.map((user) => user.userId))
  }, [devBattleUsers])

  const players = useMemo<WorldPlayer[]>(() => {
    return snapshotPlayers.map((playerState) => {
      const profile = resolveDisplayProfile(playerState.id, devBattleUserByID)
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
  }, [devBattleUserByID, selfPlayerId, snapshotPlayers])

  // keep selection stable if target disappears
  useEffect(() => {
    if (!selectedPlayerId) return
    const selectedStillExists = players.some((p) => p.id === selectedPlayerId && !p.isSelf)
    if (!selectedStillExists) setSelectedPlayerId(null)
  }, [players, selectedPlayerId])

  // background music bootstrap (kept from frontend_updates)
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
    if (!music) return
    music.muted = musicMuted
    music.volume = Math.max(0, Math.min(musicVolume, 1))
    if (!musicMuted) void music.play().catch(() => {})
  }, [musicMuted, musicVolume])

  useEffect(() => {
    selfPlayerIdRef.current = selfPlayerId
  }, [selfPlayerId])

  useEffect(() => {
    let cancelled = false
    setDevBattleUsersError(null)
    getDevBattleUsers()
      .then((users) => {
        if (cancelled) return
        setDevBattleUsers(users)
      })
      .catch((error) => {
        if (cancelled) return
        setDevBattleUsers([])
        setDevBattleUsersError(error instanceof Error ? error.message : 'Failed to load battle users')
      })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    let cancelled = false

    getInventory()
      .then((terms) => {
        if (!cancelled) {
          setOwnedTerms(
            terms.map((term) => ({
              ...term,
              iconPath: resolveTermImageUrl(term.iconPath, term.termKey, term.name),
            })),
          )
        }
      })
      .catch((error) => {
        console.error('Failed to load inventory', error)
        if (!cancelled) {
          setOwnedTerms([])
        }
      })

    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    const availableIDs = new Set(ownedTerms.map((term) => term.id))
    setSelectedBattleTermIDs((current) => current.filter((termID) => availableIDs.has(termID)))
  }, [ownedTerms])

  // backend/world socket (main)
  useEffect(() => {
    let cancelled = false
    setDevBattleUsersError(null)
    getDevBattleUsers()
      .then((users) => {
        if (cancelled) return
        setDevBattleUsers(users)
      })
      .catch((error) => {
        if (cancelled) return
        setDevBattleUsers([])
        setDevBattleUsersError(error instanceof Error ? error.message : 'Failed to load battle users')
      })
    return () => {
      cancelled = true
    }
  }, [])

  // backend/world socket (main)
  useEffect(() => {
    setPresence('connecting')
    setWorldError(null)
    setWorldId('')
    setWorldTick(0)
    setWorldMap(null)
    setSnapshotPlayers([])
    setEncounters([])
    setSelfPlayerId(null)
    setSelectedPlayerId(null)
    setIncomingInvite(null)
    setOutgoingInvite(null)
    setIsRespondingInvite(false)
    setBattleError(null)
    setIsCreatingWildBattle(false)

    const api = new WorldSocketApi(worldWSURL)
    worldApiRef.current = api
    const removeKeyboard = api.bindKeyboardInput(window)
    const unsubscribe = api.subscribe((event) => {
      switch (event.type) {
        case 'open':
          setPresence('connecting')
          return
        case 'closed':
          setPresence('closed')
          setOutgoingInvite(null)
          setIncomingInvite(null)
          return
        case 'error':
          setWorldError(event.error)
          return
        case 'connected':
          setPresence('connected')
          setWorldId(event.worldId)
          if (event.map) setWorldMap(event.map)
          if (event.pokemons) setEncounters(event.pokemons)
          return
        case 'player_added': {
          setSelfPlayerId(event.playerId)
          if (event.map) setWorldMap(event.map)
          if (event.pokemons) setEncounters(event.pokemons)

          const player = event.player
          if (player != null) {
            setSnapshotPlayers(prev => upsertSnapshotPlayer(prev, player))
          }
          return
        }
        case 'player_disconnected':
          setSelfPlayerId(null)
          return
        case 'world_tick':
          setWorldTick(event.tick)
          if (event.map) setWorldMap(event.map)
          if (event.snapshot) setSnapshotPlayers(event.snapshot.players)
          if (event.pokemons) setEncounters(event.pokemons)
          return
        case 'battle_invite_received':
          setIncomingInvite({
            inviteId: event.inviteId,
            fromPlayerId: event.fromPlayerId,
            expiresAt: event.expiresAt,
          })
          setBattleError(null)
          return
        case 'battle_invite_pending':
          setOutgoingInvite({
            inviteId: event.inviteId,
            toPlayerId: event.toPlayerId,
            expiresAt: event.expiresAt,
          })
          setBattleError(null)
          return
        case 'battle_invite_rejected':
          setOutgoingInvite((current) => (current && current.inviteId === event.inviteId ? null : current))
          setBattleError(`Battle invite rejected by ${shortNameFromID(event.byPlayerId)}.`)
          return
        case 'battle_invite_expired':
          setOutgoingInvite((current) => (current && current.inviteId === event.inviteId ? null : current))
          setIncomingInvite((current) => (current && current.inviteId === event.inviteId ? null : current))
          setIsRespondingInvite(false)
          setBattleError('Battle invite expired.')
          return
        case 'battle_invite_failed':
          setOutgoingInvite((current) => {
            if (event.inviteId.length === 0) return null
            return current && current.inviteId === event.inviteId ? null : current
          })
          setIncomingInvite((current) => {
            if (event.inviteId.length === 0) return current
            return current && current.inviteId === event.inviteId ? null : current
          })
          setIsRespondingInvite(false)
          setBattleError(event.reason)
          return
        case 'battle_invite_accepted':
          setOutgoingInvite(null)
          setIncomingInvite(null)
          setIsRespondingInvite(false)
          if (!selfPlayerIdRef.current) {
            setBattleError('Battle accepted but local player id is unavailable.')
            return
          }
          if (!event.battleId) {
            setBattleError('Battle accepted without a valid battle id.')
            return
          }
          void transitionToAcceptedBattle(event.battleId)
          return
      }
    })

    api.connect()

    return () => {
      unsubscribe()
      removeKeyboard()
      api.disconnect()
      if (worldApiRef.current === api) {
        worldApiRef.current = null
      }
    }
  }, [transitionToAcceptedBattle, worldWSURL])

  useEffect(() => {
    if (!transitionToken) {
      return
    }
    if (presence !== 'connected') {
      return
    }
    if (!selfPlayerId) {
      return
    }
    markRouteReady(transitionToken)
  }, [markRouteReady, presence, selfPlayerId, transitionToken])

  const selfPlayer = useMemo(() => {
    if (!selfPlayerId) return null
    return players.find((p) => p.id === selfPlayerId) ?? null
  }, [players, selfPlayerId])

  const selectedPlayer = selectedPlayerId
    ? players.find((p) => p.id === selectedPlayerId && !p.isSelf) ?? null
    : null

  const nearbyPlayer = useMemo(() => {
    if (!selfPlayer) return null
    let nearest: { player: WorldPlayer; distance: number } | null = null
    for (const player of players) {
      if (player.isSelf) continue
      const distance = Math.hypot(selfPlayer.position.x - player.position.x, selfPlayer.position.y - player.position.y)
      if (distance > BATTLE_PROXIMITY_TILES) continue
      if (!nearest || distance < nearest.distance) nearest = { player, distance }
    }
    return nearest?.player ?? null
  }, [players, selfPlayer])

  const nearbyEncounter = useMemo(() => {
    if (!selfPlayer) return null
    let nearest: { encounter: WorldEncounter; distance: number } | null = null
    for (const encounter of encounters) {
      const distance = Math.hypot(
        selfPlayer.position.x - encounter.tile.x,
        selfPlayer.position.y - encounter.tile.y,
      )
      if (distance > BATTLE_PROXIMITY_TILES) continue
      if (!nearest || distance < nearest.distance) nearest = { encounter, distance }
    }
    return nearest?.encounter ?? null
  }, [encounters, selfPlayer])

  const handleInviteToBattle = () => {
    if (!selfPlayer || !nearbyPlayer || outgoingInvite || incomingInvite || isRespondingInvite || isTransitioning) return
    if (selectedBattleTermIDs.length < 1) {
      setTermSelectionError('at least one term needed to go into battle')
      return
    }
    if (!isBattleEligiblePlayerID(selfPlayer.id, battleEligibleIDs)) {
      setBattleError('Your player is not battle-eligible.')
      return
    }
    if (!isBattleEligiblePlayerID(nearbyPlayer.id, battleEligibleIDs)) {
      setBattleError('Target player is not battle-eligible for PvP.')
      return
    }
    if (!worldApiRef.current) {
      setBattleError('World socket is not connected yet.')
      return
    }
    setTermSelectionError(null)
    setBattleError(null)
    worldApiRef.current.requestBattleInvite(nearbyPlayer.id, selectedBattleTermIDs)
  }

  const handleStartWildBattle = async () => {
    if (!selfPlayer || !nearbyEncounter || isCreatingWildBattle || isTransitioning) return
    if (selectedBattleTermIDs.length < 1) {
      setTermSelectionError('at least one term needed to go into battle')
      return
    }
    if (!isBattleEligiblePlayerID(selfPlayer.id, battleEligibleIDs)) {
      setBattleError('Your player is not battle-eligible.')
      return
    }

    setIsCreatingWildBattle(true)
    setTermSelectionError(null)
    setBattleError(null)

    let token: string | null = null
    try {
      token = await beginCover('Preparing battle...')
      const result = await createDevWildBattle(
        nearbyEncounter.id,
        nearbyEncounter.species,
        nearbyEncounter.level,
        selectedBattleTermIDs,
      )
      worldApiRef.current?.notifyWildBattleStarted(nearbyEncounter.id)
      navigateToBattleRoute(result.battleId, token)
    } catch (error) {
      if (token) {
        abortTransition(token)
      }
      setBattleError(error instanceof Error ? error.message : 'Failed to initialize wild battle')
    } finally {
      setIsCreatingWildBattle(false)
    }
  }

  const handleIncomingInviteResponse = (accept: boolean) => {
    if (!incomingInvite || !worldApiRef.current || isRespondingInvite) return
    if (accept && selectedBattleTermIDs.length < 1) {
      setTermSelectionError('at least one term needed to go into battle')
      return
    }
    setIsRespondingInvite(true)
    setTermSelectionError(null)
    setBattleError(null)
    worldApiRef.current.respondToBattleInvite(incomingInvite.inviteId, accept, selectedBattleTermIDs)
    if (!accept) {
      setIncomingInvite(null)
      setIsRespondingInvite(false)
    }
  }

  const handleToggleBattleTermSelection = (termID: string) => {
    setSelectedBattleTermIDs((current) => {
      if (current.includes(termID)) {
        setTermSelectionError(null)
        return current.filter((id) => id !== termID)
      }
      if (current.length >= 3) {
        setTermSelectionError("can't select more than 3")
        return current
      }
      setTermSelectionError(null)
      return [...current, termID]
    })
  }

  return (
    <main className="world-layout">
      <section className="world-main">
        <header className="world-header">
          <h1>CS Term Fighter World</h1>
          <p>
            Signed in as <strong>{user?.username ?? 'Unknown'}</strong>{' '}
            <button className="player-battle-button" type="button" onClick={() => void logout()}>
              Log out
            </button>
          </p>
          <p>
            Backend-authoritative navigation (WASD/arrows). Connection: <strong>{presence}</strong>
            {worldId ? (
              <>
                {' '}
                | World: <code>{worldId}</code>
              </>
            ) : null}{' '}
            | Tick: {worldTick} | Encounters: {encounters.length}
          </p>
          <p>
            Current player: <code>{(selfPlayer?.id ?? requestedPlayerId) || '(auto-assigned by server)'}</code>
            {selfPlayer ? (
              <>
                {' '}
                | Position: ({selfPlayer.position.x}, {selfPlayer.position.y})
              </>
            ) : null}
          </p>
          <p>
            World websocket: <code>{worldWSURL}</code>
          </p>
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
          {nearbyEncounter ? (
            <p>
              Nearby wild encounter: <strong>{nearbyEncounter.species}</strong> (Lv {nearbyEncounter.level})
            </p>
          ) : (
            <p>No wild encounter in battle range (within {BATTLE_PROXIMITY_TILES} tiles).</p>
          )}
          {devBattleUsersError ? <p className="player-panel-muted">Battle user lookup error: {devBattleUsersError}</p> : null}
          {outgoingInvite ? (
            <p>
              Battle invite pending for <code>{outgoingInvite.toPlayerId}</code>
              {outgoingInvite.expiresAt ? ` (expires ${outgoingInvite.expiresAt})` : ''}.
            </p>
          ) : null}
          {incomingInvite ? (
            <p>
              Incoming battle invite from <code>{incomingInvite.fromPlayerId}</code>.
            </p>
          ) : null}
          {battleError ? <p className="player-panel-muted">Battle init error: {battleError}</p> : null}
        </header>

        <div className="world-canvas-shell">
          <WorldCanvas
            world={world}
            terrain={terrain}
            players={players}
            encounters={encounters}
            selectedPlayerId={selectedPlayerId}
            onPlayerClick={(player) => setSelectedPlayerId(player && !player.isSelf ? player.id : null)}
          />
        </div>
      </section>

      <aside className="world-sidebar">
        <div className="world-sidebar-top">
          {selfPlayer ? (
            <PlayerInfoPanel
            world={world}
            terrain={terrain}
            selfPlayer={selfPlayer}
            inspectedPlayer={selectedPlayer}
            proximityTarget={nearbyPlayer}
            nearbyEncounter={nearbyEncounter}
            isCreatingBattle={Boolean(outgoingInvite) || isRespondingInvite}
            isCreatingWildBattle={isCreatingWildBattle}
            onInviteToBattle={handleInviteToBattle}
            onStartWildBattle={handleStartWildBattle}
          />
          ) : (
            <aside className="player-panel">
              <h2>Your Player</h2>
              <p className="player-panel-muted">Waiting for player join confirmation from world server...</p>
              {worldError ? <p className="player-panel-muted">World error: {worldError}</p> : null}
            </aside>
          )}
        </div>
        <div className="world-sidebar-bottom">
          <InventoryPanel
            terms={ownedTerms}
            selectedTermIds={selectedBattleTermIDs}
            selectionError={termSelectionError}
            onToggleTermSelection={handleToggleBattleTermSelection}
          />
        </div>
      </aside>

      {incomingInvite ? (
        <div className="settings-menu" role="dialog" aria-modal="true" aria-label="Battle invitation">
          <h3>Battle Invitation</h3>
          <p>
            <code>{incomingInvite.fromPlayerId}</code> invited you to battle.
          </p>
          {incomingInvite.expiresAt ? <p>Expires at: {incomingInvite.expiresAt}</p> : null}
          <div className="settings-row">
            <button
              className="player-battle-button"
              type="button"
              onClick={() => handleIncomingInviteResponse(true)}
              disabled={isRespondingInvite}
            >
              {isRespondingInvite ? 'Accepting...' : 'Accept'}
            </button>
            <button
              className="player-battle-button"
              type="button"
              onClick={() => handleIncomingInviteResponse(false)}
              disabled={isRespondingInvite}
            >
              Decline
            </button>
          </div>
        </div>
      ) : null}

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

function upsertSnapshotPlayer(players: SnapshotPlayer[], player: SnapshotPlayer): SnapshotPlayer[] {
  const next = players.filter((entry) => entry.id !== player.id)
  next.push(player)
  return next
}

function resolveDisplayProfile(id: string, knownProfiles: Map<string, DevBattleUser>): DisplayProfile {
  const known = knownProfiles.get(id)
  if (known) {
    return {
      id: known.userId,
      username: known.username,
      elo: known.elo,
      avatarUrl: known.avatarUrl || DEFAULT_AVATAR,
      color: colorFromID(known.userId),
    }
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
  if (id.length === 0) return 'guest'
  if (id.length <= 10) return id
  return `${id.slice(0, 8)}...`
}

function isBattleEligiblePlayerID(playerID: string, eligibleIDs: Set<string>): boolean {
  const trimmed = playerID.trim()
  if (!UUID_LIKE_PATTERN.test(trimmed)) return false
  if (eligibleIDs.size === 0) return true
  return eligibleIDs.has(trimmed)
}

function colorFromID(id: string): string {
  let hash = 0
  for (let i = 0; i < id.length; i += 1) {
    hash = (hash * 31 + id.charCodeAt(i)) >>> 0
  }
  const hue = hash % 360
  return `hsl(${hue}, 70%, 60%)`
}
