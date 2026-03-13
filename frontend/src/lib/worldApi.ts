import type { WorldEncounter } from '../types/world.js'

const PRODUCTION_WORLD_API_BASE_URL = 'https://cs-term-fighter-world-server.onrender.com'
const LOCAL_WORLD_API_BASE_URL = 'http://localhost:8080'

const WORLD_API_BASE = resolveWorldApiBase()

function resolveWorldApiBase(): string {
  const configured =
    ((import.meta as ImportMeta & { env?: Record<string, string | undefined> }).env?.VITE_WORLD_API_BASE_URL as string | undefined)
      ?.trim()
      .replace(/\/+$/, '')
  if (configured) {
    return configured
  }

  if (typeof window !== 'undefined') {
    const host = window.location.hostname.toLowerCase()
    if (host === 'localhost' || host === '127.0.0.1') {
      return LOCAL_WORLD_API_BASE_URL
    }
  }

  return PRODUCTION_WORLD_API_BASE_URL
}

type EncounterListResponse = {
  worldId: string
  encounters: WorldEncounter[]
}

export async function getWorldEncounters(): Promise<WorldEncounter[]> {
  const response = await fetch(`${WORLD_API_BASE}/api/encounters`)
  if (!response.ok) {
    throw new Error(`Failed to load encounters (${response.status})`)
  }
  const payload = (await response.json()) as EncounterListResponse
  if (!Array.isArray(payload.encounters)) {
    return []
  }
  return payload.encounters
    .map((encounter) => ({
      ...encounter,
      level: clampWildLevel(encounter.level),
    }))
    .filter((encounter) => Number.isFinite(encounter.tile?.x) && Number.isFinite(encounter.tile?.y))
}

function clampWildLevel(level: number): number {
  if (!Number.isFinite(level)) return 1
  if (level < 1) return 1
  if (level > 4) return 4
  return Math.round(level)
}
