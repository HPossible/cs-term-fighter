import type { BattleState, CreateBattleResponse } from '../types/battle.js'

const API_BASE =
  ((import.meta as ImportMeta & { env?: Record<string, string | undefined> }).env?.VITE_API_BASE_URL as string | undefined)
  ?? 'http://localhost:3001'

type JsonObject = Record<string, unknown>

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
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

export function createDevBattle(playerAId: string, playerBId: string): Promise<CreateBattleResponse> {
  return request('/api/dev/battles', {
    method: 'POST',
    body: JSON.stringify({ playerAId, playerBId }),
  })
}

export function getBattle(battleId: string): Promise<BattleState> {
  return request(`/api/battles/${battleId}`)
}

export function submitMove(battleId: string, playerId: string, moveId: string): Promise<BattleState> {
  return request(`/api/battles/${battleId}/actions`, {
    method: 'POST',
    headers: { 'X-User-Id': playerId },
    body: JSON.stringify({ playerId, actionType: 'MOVE', moveId }),
  })
}

export function selectActiveTerm(battleId: string, playerId: string, termId: string): Promise<BattleState> {
  return request(`/api/battles/${battleId}/select-active-term`, {
    method: 'POST',
    headers: { 'X-User-Id': playerId },
    body: JSON.stringify({ playerId, termId }),
  })
}

export function forfeitBattle(battleId: string, playerId: string): Promise<BattleState> {
  return request(`/api/battles/${battleId}/forfeit`, {
    method: 'POST',
    headers: { 'X-User-Id': playerId },
    body: JSON.stringify({ playerId }),
  })
}

export function getBattleWsUrl(battleId: string, userId: string): string {
  const apiBase = new URL(API_BASE)
  const wsProtocol = apiBase.protocol === 'https:' ? 'wss:' : 'ws:'
  const url = new URL(`${wsProtocol}//${apiBase.host}/ws/battles/${battleId}`)
  url.searchParams.set('userId', userId)
  return url.toString()
}
