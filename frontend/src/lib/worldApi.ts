import type { WorldEncounter } from '../types/world.js'

const configuredWorldAPIBase =
  (((import.meta as ImportMeta & { env?: Record<string, string | undefined> }).env?.VITE_WORLD_API_BASE_URL as string | undefined)
    ?? '')
    .replace(/\/$/, '')
const isLocalhost =
  typeof window !== 'undefined' &&
  (window.location.hostname === 'localhost' || window.location.hostname === '127.0.0.1')
const WORLD_API_BASE = configuredWorldAPIBase || (isLocalhost ? 'http://localhost:8080' : '')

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
