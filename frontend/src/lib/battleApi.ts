import type { BattleState, CreateBattleResponse } from '../types/battle.js'
import type { OwnedTermInventoryEntry } from '../types/inventory.js'

const PRODUCTION_BACKEND_BASE_URL = 'https://cs-term-fighter-backend.onrender.com'
const LOCAL_BACKEND_BASE_URL = 'http://localhost:3001'

const API_BASE = resolveApiBase()

function resolveApiBase(): string {
  const configured =
    ((import.meta as ImportMeta & { env?: Record<string, string | undefined> }).env?.VITE_API_BASE_URL as string | undefined)
      ?.trim()
      .replace(/\/+$/, '')
  if (configured) {
    return configured
  }

  if (typeof window !== 'undefined') {
    const host = window.location.hostname.toLowerCase()
    if (host === 'localhost' || host === '127.0.0.1') {
      return LOCAL_BACKEND_BASE_URL
    }
  }

  return PRODUCTION_BACKEND_BASE_URL
}

type JsonObject = Record<string, unknown>

type InventoryMove = {
  name: string
}

type InventoryTermResponse = {
  ownedTermId: string
  name: string
  nickname?: string
  termKey: string
  rarity: 'COMMON' | 'RARE' | 'LEGENDARY' | string
  level: number
  xp: number
  hp: number
  maxHp: number
  power: number
  moves?: InventoryMove[]
}

type InventoryResponse = {
  terms?: InventoryTermResponse[]
}

export type DevBattleUser = {
  userId: string
  username: string
  elo: number
  avatarUrl?: string
  termCount: number
}

export type AuthUser = {
  userId: string
  username: string
  email?: string
  avatarUrl?: string
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    credentials: 'include',
    cache: 'no-store',
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init.headers ?? {}),
    },
  })

  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as JsonObject | null
    const message = typeof body?.error === 'string' ? body.error : `Request failed (${response.status})`
    throw new Error(message)
  }

  return response.json() as Promise<T>
}

export function createDevBattle(playerAId: string, playerBId: string, playerATermIds: string[] = [], playerBTermIds: string[] = []): Promise<CreateBattleResponse> {
  return request('/api/dev/battles', {
    method: 'POST',
    body: JSON.stringify({ playerAId, playerBId, playerATermIds, playerBTermIds }),
  })
}

export function createDevWildBattle(encounterId: string, species: string, level: number, selectedTermIds: string[] = []): Promise<CreateBattleResponse> {
  return request('/api/dev/wild-battles', {
    method: 'POST',
    body: JSON.stringify({ encounterId, species, level, selectedTermIds }),
  })
}

export function getDevBattleUsers(limit = 64): Promise<DevBattleUser[]> {
  const safeLimit = Number.isFinite(limit) && limit > 0 ? Math.min(Math.floor(limit), 100) : 64
  return request<{ users?: DevBattleUser[] }>(`/api/dev/battle-users?limit=${safeLimit}`).then((payload) =>
    Array.isArray(payload.users) ? payload.users : [],
  )
}

export function getBattle(battleId: string): Promise<BattleState> {
  return request(`/api/battles/${battleId}`)
}

export function submitMove(battleId: string, moveId: string): Promise<BattleState> {
  return request(`/api/battles/${battleId}/actions`, {
    method: 'POST',
    body: JSON.stringify({ actionType: 'MOVE', moveId }),
  })
}

export function selectActiveTerm(battleId: string, termId: string): Promise<BattleState> {
  return request(`/api/battles/${battleId}/select-active-term`, {
    method: 'POST',
    body: JSON.stringify({ termId }),
  })
}

export function forfeitBattle(battleId: string): Promise<BattleState> {
  return request(`/api/battles/${battleId}/forfeit`, {
    method: 'POST',
    body: JSON.stringify({}),
  })
}

export function getBattleWsUrl(battleId: string): string {
  if (API_BASE && API_BASE.length > 0) {
    const apiBase = new URL(API_BASE)
    const wsProtocol = apiBase.protocol === 'https:' ? 'wss:' : 'ws:'
    return `${wsProtocol}//${apiBase.host}/ws/battles/${battleId}`
  }

  if (typeof window !== 'undefined' && window.location?.origin) {
    const pageBase = new URL(window.location.origin)
    const wsProtocol = pageBase.protocol === 'https:' ? 'wss:' : 'ws:'
    return `${wsProtocol}//${pageBase.host}/ws/battles/${battleId}`
  }

  return `ws://localhost:5173/ws/battles/${battleId}`
}

export function getAuthMe(): Promise<AuthUser> {
  return request<AuthUser>('/api/auth/me')
}

export function logoutAuth(): Promise<{ status: string }> {
  return request<{ status: string }>('/api/auth/logout', {
    method: 'POST',
    body: JSON.stringify({}),
  })
}

export function getInventory(): Promise<OwnedTermInventoryEntry[]> {
  return request<InventoryResponse>('/api/inventory').then((payload) =>
    Array.isArray(payload.terms)
      ? payload.terms.map((term) => ({
          id: term.ownedTermId,
          userId: '',
          termDefinitionId: '',
          termKey: term.termKey ?? '',
          name: term.name,
          rarity: (term.rarity === 'COMMON' || term.rarity === 'RARE' || term.rarity === 'LEGENDARY'
            ? term.rarity
            : 'COMMON'),
          nickname: term.nickname?.trim() ? term.nickname : undefined,
          level: term.level,
          xp: term.xp,
          currentHp: term.hp,
          maxHp: term.maxHp,
          power: term.power,
          moves: Array.isArray(term.moves) ? term.moves.map((move) => move.name) : [],
          iconPath: '',
        }))
      : [],
  )
}
