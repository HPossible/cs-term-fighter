import type { TerrainTile } from '../types/world.js'

const UUID_LIKE_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export function mapCharToTileType(ch: string, x: number, y: number): TerrainTile['type'] {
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

export function shortNameFromID(id: string): string {
  if (id.length === 0) return 'guest'
  if (id.length <= 10) return id
  return `${id.slice(0, 8)}...`
}

export function isBattleEligiblePlayerID(playerID: string, eligibleIDs: Set<string>): boolean {
  const trimmed = playerID.trim()
  if (!UUID_LIKE_PATTERN.test(trimmed)) return false
  if (eligibleIDs.size === 0) return true
  return eligibleIDs.has(trimmed)
}

export function colorFromID(id: string): string {
  let hash = 0
  for (let i = 0; i < id.length; i += 1) {
    hash = (hash * 31 + id.charCodeAt(i)) >>> 0
  }
  const hue = hash % 360
  return `hsl(${hue}, 70%, 60%)`
}
