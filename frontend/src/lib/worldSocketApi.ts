import type { GridPosition, WorldEncounter } from '../types/world.js'

export type MovementInput = {
  up: boolean
  down: boolean
  left: boolean
  right: boolean
}

export type WorldMapState = {
  width: number
  height: number
  tileSize: number
  walkable: boolean[]
  rows?: string[]
  text?: string
}

export type SnapshotPlayer = {
  id: string
  tile: GridPosition
  inputMask: number
  lastHitTerrain: boolean
  lastBlockedByPeer: boolean
  lastEnteredTile: boolean
  lastTick: number
}

export type SnapshotOccupancy = {
  tile: GridPosition
  playerIDs: string[]
}

export type WorldSnapshot = {
  tick: number
  updatedAt: string
  players: SnapshotPlayer[]
  occupancy: SnapshotOccupancy[]
}

export type WorldSocketEvent =
  | { type: 'open' }
  | { type: 'closed'; code: number; reason: string; wasClean: boolean }
  | { type: 'error'; error: string }
  | { type: 'connected'; worldId: string; map?: WorldMapState; pokemons?: WorldEncounter[] }
  | {
      type: 'player_added'
      worldId: string
      playerId: string
      player?: SnapshotPlayer
      map?: WorldMapState
      pokemons?: WorldEncounter[]
    }
  | { type: 'player_disconnected'; worldId: string }
  | {
      type: 'world_tick'
      worldId: string
      tick: number
      snapshot?: WorldSnapshot
      map?: WorldMapState
      pokemons?: WorldEncounter[]
    }
  | {
      type: 'battle_invite_received'
      inviteId: string
      fromPlayerId: string
      expiresAt?: string
    }
  | {
      type: 'battle_invite_pending'
      inviteId: string
      toPlayerId: string
      expiresAt?: string
    }
  | {
      type: 'battle_invite_rejected'
      inviteId: string
      byPlayerId: string
    }
  | {
      type: 'battle_invite_expired'
      inviteId: string
    }
  | {
      type: 'battle_invite_accepted'
      inviteId: string
      battleId: string
      playerAId: string
      playerBId: string
    }
  | {
      type: 'battle_invite_failed'
      inviteId: string
      reason: string
    }

type RawTilePos = { X: number; Y: number }
type RawPlayerState = {
  ID: string
  Tile: RawTilePos
  Input: number
  LastHitTerrain: boolean
  LastBlockedByPeer: boolean
  LastEnteredTile: boolean
  LastTick: number
}
type RawTileOccupancy = { Tile: RawTilePos; PlayerIDs: string[] }
type RawSnapshot = {
  Tick: number
  UpdatedAt: string
  Players: RawPlayerState[]
  Occupancy: RawTileOccupancy[]
}
type RawMapState = {
  width: number
  height: number
  tileSize: number
  walkable: boolean[]
  rows?: string[]
  text?: string
}
type RawWildPokemon = {
  id: string
  species: string
  level: number
  tile: RawTilePos
}

const EMPTY_INPUT: MovementInput = {
  up: false,
  down: false,
  left: false,
  right: false,
}

const KEY_TO_DIRECTION: Record<string, keyof MovementInput> = {
  ArrowUp: 'up',
  ArrowDown: 'down',
  ArrowLeft: 'left',
  ArrowRight: 'right',
  w: 'up',
  s: 'down',
  a: 'left',
  d: 'right',
}

export function defaultWorldSocketURL(): string {
  const configuredURL = (import.meta.env.VITE_WORLD_WS_URL as string | undefined)?.trim()
  if (configuredURL && configuredURL.length > 0) {
    return configuredURL
  }

  if (typeof window === 'undefined') {
    return 'ws://localhost:8080/ws'
  }

  const hostName = window.location.hostname.toLowerCase()
  if (hostName !== 'localhost' && hostName !== '127.0.0.1') {
    return 'wss://cs-term-fighter-world-server.onrender.com/ws'
  }

  const protocol = window.location.protocol === 'https:' ? 'wss' : 'ws'
  const configuredHost = (import.meta.env.VITE_WORLD_WS_HOST as string | undefined)?.trim()
  const host = configuredHost && configuredHost.length > 0 ? configuredHost : `${window.location.hostname}:8080`
  return `${protocol}://${host}/ws`
}

export class WorldSocketApi {
  private socket: WebSocket | null = null
  private readonly url: string
  private readonly listeners = new Set<(event: WorldSocketEvent) => void>()
  private lastInput: MovementInput = { ...EMPTY_INPUT }

  constructor(url: string = defaultWorldSocketURL()) {
    this.url = url
  }

  connect(): void {
    if (this.socket && (this.socket.readyState === WebSocket.OPEN || this.socket.readyState === WebSocket.CONNECTING)) {
      return
    }

    const socket = new WebSocket(this.url)
    this.socket = socket

    socket.onopen = () => {
      this.emit({ type: 'open' })
    }

    socket.onclose = (event) => {
      this.emit({
        type: 'closed',
        code: event.code,
        reason: event.reason,
        wasClean: event.wasClean,
      })
      if (this.socket === socket) {
        this.socket = null
      }
    }

    socket.onerror = () => {
      this.emit({ type: 'error', error: 'world: websocket transport error' })
    }

    socket.onmessage = (event) => {
      const parsed = safeParseJSON(event.data)
      if (!parsed) {
        this.emit({ type: 'error', error: 'world: malformed websocket message' })
        return
      }

      const serverEvent = decodeServerMessage(parsed)
      if (!serverEvent) {
        return
      }
      this.emit(serverEvent)
    }
  }

  subscribe(listener: (event: WorldSocketEvent) => void): () => void {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  sendInput(input: MovementInput): void {
    if (equalInput(input, this.lastInput)) {
      return
    }
    this.lastInput = { ...input }
    this.send({ type: 'input', input })
  }

  requestBattleInvite(targetPlayerId: string, selectedTermIds: string[] = []): void {
    const trimmed = targetPlayerId.trim()
    if (!trimmed) return
    this.send({ type: 'battle_invite_request', targetPlayerId: trimmed, selectedTermIds })
  }

  respondToBattleInvite(inviteId: string, accept: boolean, selectedTermIds: string[] = []): void {
    const trimmed = inviteId.trim()
    if (!trimmed) return
    this.send({ type: 'battle_invite_response', inviteId: trimmed, accept, selectedTermIds })
  }

  notifyWildBattleStarted(encounterId: string): void {
    const trimmed = encounterId.trim()
    if (!trimmed) return
    this.send({ type: 'wild_battle_started', encounterId: trimmed })
  }

  disconnect(): void {
    this.send({ type: 'disconnect' })
    if (this.socket) {
      this.socket.close()
      this.socket = null
    }
  }

  bindKeyboardInput(target: Window = window): () => void {
    const pressed = new Set<keyof MovementInput>()

    const emitInput = () => {
      const next: MovementInput = {
        up: pressed.has('up'),
        down: pressed.has('down'),
        left: pressed.has('left'),
        right: pressed.has('right'),
      }
      this.sendInput(next)
    }

    const onKeyDown = (event: KeyboardEvent) => {
      const key = event.key.length === 1 ? event.key.toLowerCase() : event.key
      const direction = KEY_TO_DIRECTION[key]
      if (!direction) {
        return
      }
      event.preventDefault()
      pressed.add(direction)
      emitInput()
    }

    const onKeyUp = (event: KeyboardEvent) => {
      const key = event.key.length === 1 ? event.key.toLowerCase() : event.key
      const direction = KEY_TO_DIRECTION[key]
      if (!direction) {
        return
      }
      pressed.delete(direction)
      emitInput()
    }

    const onBlur = () => {
      if (pressed.size === 0) {
        return
      }
      pressed.clear()
      emitInput()
    }

    target.addEventListener('keydown', onKeyDown)
    target.addEventListener('keyup', onKeyUp)
    target.addEventListener('blur', onBlur)

    return () => {
      target.removeEventListener('keydown', onKeyDown)
      target.removeEventListener('keyup', onKeyUp)
      target.removeEventListener('blur', onBlur)
      this.sendInput(EMPTY_INPUT)
    }
  }

  private emit(event: WorldSocketEvent): void {
    for (const listener of this.listeners) {
      listener(event)
    }
  }

  private send(message: Record<string, unknown>): void {
    if (!this.socket || this.socket.readyState !== WebSocket.OPEN) {
      return
    }
    this.socket.send(JSON.stringify(message))
  }
}

function decodeServerMessage(value: unknown): WorldSocketEvent | null {
  if (!isRecord(value)) {
    return null
  }

  const type = asString(value.type)
  if (!type) {
    return null
  }

  if (type === 'error') {
    return { type: 'error', error: asString(value.error) ?? 'world: unknown error' }
  }

  if (type === 'connected') {
    return {
      type: 'connected',
      worldId: asString(value.worldId) ?? '',
      map: mapFromRaw(value.map),
      pokemons: pokemonsFromRaw(value.pokemons),
    }
  }

  if (type === 'player_added') {
    return {
      type: 'player_added',
      worldId: asString(value.worldId) ?? '',
      playerId: asString(value.playerId) ?? '',
      map: mapFromRaw(value.map),
      player: playerFromRaw(value.player),
      pokemons: pokemonsFromRaw(value.pokemons),
    }
  }

  if (type === 'player_disconnected') {
    return {
      type: 'player_disconnected',
      worldId: asString(value.worldId) ?? '',
    }
  }

  if (type === 'world_tick') {
    return {
      type: 'world_tick',
      worldId: asString(value.worldId) ?? '',
      tick: asNumber(value.tick) ?? 0,
      map: mapFromRaw(value.map),
      snapshot: snapshotFromRaw(value.snapshot),
      pokemons: pokemonsFromRaw(value.pokemons),
    }
  }

  if (type === 'battle_invite_received') {
    return {
      type: 'battle_invite_received',
      inviteId: asString(value.inviteId) ?? '',
      fromPlayerId: asString(value.fromPlayerId) ?? '',
      expiresAt: asString(value.expiresAt),
    }
  }

  if (type === 'battle_invite_pending') {
    return {
      type: 'battle_invite_pending',
      inviteId: asString(value.inviteId) ?? '',
      toPlayerId: asString(value.toPlayerId) ?? '',
      expiresAt: asString(value.expiresAt),
    }
  }

  if (type === 'battle_invite_rejected') {
    return {
      type: 'battle_invite_rejected',
      inviteId: asString(value.inviteId) ?? '',
      byPlayerId: asString(value.byPlayerId) ?? '',
    }
  }

  if (type === 'battle_invite_expired') {
    return {
      type: 'battle_invite_expired',
      inviteId: asString(value.inviteId) ?? '',
    }
  }

  if (type === 'battle_invite_accepted') {
    return {
      type: 'battle_invite_accepted',
      inviteId: asString(value.inviteId) ?? '',
      battleId: asString(value.battleId) ?? '',
      playerAId: asString(value.playerAId) ?? '',
      playerBId: asString(value.playerBId) ?? '',
    }
  }

  if (type === 'battle_invite_failed') {
    const reason = asString(value.reason)
    return {
      type: 'battle_invite_failed',
      inviteId: asString(value.inviteId) ?? '',
      reason: reason && reason.length > 0 ? reason : asString(value.error) ?? 'battle invite failed',
    }
  }

  return null
}

export function decodeWorldSocketEventForTest(value: unknown): WorldSocketEvent | null {
  return decodeServerMessage(value)
}

function mapFromRaw(value: unknown): WorldMapState | undefined {
  if (!isRecord(value)) {
    return undefined
  }
  const raw = value as Partial<RawMapState>
  if (typeof raw.width !== 'number' || typeof raw.height !== 'number' || typeof raw.tileSize !== 'number' || !Array.isArray(raw.walkable)) {
    return undefined
  }

  const rows =
    Array.isArray(raw.rows) &&
    raw.rows.length === raw.height &&
    raw.rows.every((entry): entry is string => typeof entry === 'string' && entry.length === raw.width)
      ? raw.rows
      : undefined
  const text = typeof raw.text === 'string' ? raw.text : undefined

  return {
    width: raw.width,
    height: raw.height,
    tileSize: raw.tileSize,
    walkable: raw.walkable.map((entry) => Boolean(entry)),
    rows,
    text,
  }
}

function snapshotFromRaw(value: unknown): WorldSnapshot | undefined {
  if (!isRecord(value)) {
    return undefined
  }
  const raw = value as Partial<RawSnapshot>
  if (!Array.isArray(raw.Players) || !Array.isArray(raw.Occupancy)) {
    return undefined
  }

  const players = raw.Players.map(playerFromRaw).filter((player): player is SnapshotPlayer => player !== undefined)
  const occupancy = raw.Occupancy.map(occupancyFromRaw).filter((entry): entry is SnapshotOccupancy => entry !== undefined)

  return {
    tick: typeof raw.Tick === 'number' ? raw.Tick : 0,
    updatedAt: typeof raw.UpdatedAt === 'string' ? raw.UpdatedAt : '',
    players,
    occupancy,
  }
}

function pokemonsFromRaw(value: unknown): WorldEncounter[] | undefined {
  if (!Array.isArray(value)) {
    return undefined
  }

  const out: WorldEncounter[] = []
  for (const item of value) {
    if (!isRecord(item)) {
      continue
    }
    const raw = item as Partial<RawWildPokemon>
    const id = asString(raw.id)
    const species = asString(raw.species)
    const rawLevel = asNumber(raw.level)
    const tile = tileFromRaw(raw.tile)
    if (!id || !species || !tile) {
      continue
    }
    const level = typeof rawLevel === 'number' ? clampWildLevel(Math.round(rawLevel)) : 1
    out.push({ id, species, level, tile })
  }
  return out
}

function playerFromRaw(value: unknown): SnapshotPlayer | undefined {
  if (!isRecord(value)) {
    return undefined
  }
  const raw = value as Partial<RawPlayerState>
  if (typeof raw.ID !== 'string' || !isRecord(raw.Tile)) {
    return undefined
  }
  const tile = tileFromRaw(raw.Tile)
  if (!tile) {
    return undefined
  }

  return {
    id: raw.ID,
    tile,
    inputMask: typeof raw.Input === 'number' ? raw.Input : 0,
    lastHitTerrain: Boolean(raw.LastHitTerrain),
    lastBlockedByPeer: Boolean(raw.LastBlockedByPeer),
    lastEnteredTile: Boolean(raw.LastEnteredTile),
    lastTick: typeof raw.LastTick === 'number' ? raw.LastTick : 0,
  }
}

function occupancyFromRaw(value: unknown): SnapshotOccupancy | undefined {
  if (!isRecord(value)) {
    return undefined
  }
  const raw = value as Partial<RawTileOccupancy>
  if (!isRecord(raw.Tile) || !Array.isArray(raw.PlayerIDs)) {
    return undefined
  }
  const tile = tileFromRaw(raw.Tile)
  if (!tile) {
    return undefined
  }

  return {
    tile,
    playerIDs: raw.PlayerIDs.filter((entry): entry is string => typeof entry === 'string'),
  }
}

function tileFromRaw(value: unknown): GridPosition | undefined {
  if (!isRecord(value)) {
    return undefined
  }
  const raw = value as Partial<RawTilePos>
  if (typeof raw.X !== 'number' || typeof raw.Y !== 'number') {
    return undefined
  }
  return { x: raw.X, y: raw.Y }
}

function safeParseJSON(value: unknown): unknown | null {
  if (typeof value !== 'string') {
    return null
  }
  try {
    return JSON.parse(value)
  } catch {
    return null
  }
}

function equalInput(a: MovementInput, b: MovementInput): boolean {
  return a.up === b.up && a.down === b.down && a.left === b.left && a.right === b.right
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function asString(value: unknown): string | undefined {
  return typeof value === 'string' ? value : undefined
}

function asNumber(value: unknown): number | undefined {
  return typeof value === 'number' ? value : undefined
}

function clampWildLevel(level: number): number {
  if (level < 1) return 1
  if (level > 4) return 4
  return level
}
