import type { GridPosition, TerrainTile, TileType, WorldConfig, WorldPlayer } from '../types/world.js'

export const DEFAULT_STEP_DURATION_MS = 130
export const WATER_STEP_DURATION_MS = 240

export function tileKey(position: GridPosition): string {
  return `${position.x},${position.y}`
}

export function clampPosition(next: GridPosition, world: WorldConfig): GridPosition {
  const x = Math.min(Math.max(next.x, 0), world.width - 1)
  const y = Math.min(Math.max(next.y, 0), world.height - 1)
  return { x, y }
}

export function generateTerrain(world: WorldConfig): TerrainTile[] {
  const terrain: TerrainTile[] = []

  for (let y = 0; y < world.height; y += 1) {
    for (let x = 0; x < world.width; x += 1) {
      let type: TileType = 'grass'

      const onMainPath = y === 11 || y === 12 || x === 20 || x === 21 || y === 6 || y === 18
      const onCreek = (x >= 28 && x <= 34 && y >= 4 && y <= 9) || (x >= 32 && x <= 35 && y >= 9 && y <= 16)
      const onForestBlockA = x >= 2 && x <= 12 && y >= 2 && y <= 10
      const onForestBlockB = x >= 25 && x <= 37 && y >= 15 && y <= 22
      const onForestBlockC = x >= 2 && x <= 12 && y >= 14 && y <= 22
      const onForestTrailA = onForestBlockA && (y === 6 || x === 6 || x === 9 || (x >= 4 && x <= 10 && y === 4))
      const onForestTrailB = onForestBlockB && (y === 18 || x === 30 || x === 34 || (x >= 28 && x <= 35 && y === 20))
      const onForestTrailC = onForestBlockC && (y === 17 || x === 6 || x === 10 || (x >= 4 && x <= 11 && y === 20))
      const inForest = onForestBlockA || onForestBlockB || onForestBlockC
      const onForestTrail = onForestTrailA || onForestTrailB || onForestTrailC
      const onGrassFieldA = x >= 14 && x <= 25 && y >= 3 && y <= 10
      const onGrassFieldB = x >= 16 && x <= 30 && y >= 21 && y <= 29
      const onGrassFieldC = x >= 34 && x <= 49 && y >= 10 && y <= 20
      const onLargeGrassField = onGrassFieldA || onGrassFieldB || onGrassFieldC
      const onFieldClearing = onLargeGrassField && ((x+y) % 9 === 0 || (x % 7 === 0 && y % 5 === 0))

      if (onMainPath) {
        type = 'path'
      } else if (onCreek) {
        type = 'water'
      } else if (onForestTrail) {
        type = 'path'
      } else if (onLargeGrassField && !onFieldClearing) {
        type = 'tall_grass'
      } else if (inForest && (x + y) % 3 === 0) {
        type = 'tree'
      } else if (inForest && (x * 7 + y * 9) % 8 === 0) {
        type = 'tall_grass'
      } else if ((x * 7 + y * 11) % 13 === 0) {
        type = 'tall_grass'
      } else if ((x * 5 + y * 3) % 23 === 0) {
        type = 'flower'
      } else if ((x * 13 + y * 17) % 71 === 0) {
        type = 'rock'
      }

      terrain.push({ x, y, type })
    }
  }

  return terrain
}

export function isWalkable(type: TileType): boolean {
  return type !== 'tree' && type !== 'rock'
}

export function getStepDurationMs(tileType: TileType): number {
  return tileType === 'water' ? WATER_STEP_DURATION_MS : DEFAULT_STEP_DURATION_MS
}

export type CanvasPoint = { x: number; y: number }

export function clientToWorldPoint(
  clientX: number,
  clientY: number,
  canvasRect: { left: number; top: number; width: number; height: number },
  canvasSize: { width: number; height: number },
  camera: { x: number; y: number },
): CanvasPoint | null {
  if (canvasRect.width === 0 || canvasRect.height === 0) {
    return null
  }

  const scaleX = canvasSize.width / canvasRect.width
  const scaleY = canvasSize.height / canvasRect.height
  const canvasX = (clientX - canvasRect.left) * scaleX
  const canvasY = (clientY - canvasRect.top) * scaleY

  return { x: canvasX + camera.x, y: canvasY + camera.y }
}

export function findNearestSelectablePlayer(
  players: WorldPlayer[],
  worldPoint: CanvasPoint,
  tileSize: number,
): WorldPlayer | null {
  const maxDistance = tileSize * 1.25
  let best: { player: WorldPlayer; distance: number } | null = null

  for (const player of players) {
    if (player.isSelf) {
      continue
    }
    const drawPosition = player.renderPosition ?? player.position
    const centerX = (drawPosition.x + 0.5) * tileSize
    const centerY = (drawPosition.y + 0.5) * tileSize
    const distance = Math.hypot(centerX - worldPoint.x, centerY - worldPoint.y)
    if (distance > maxDistance) {
      continue
    }
    if (!best || distance < best.distance) {
      best = { player, distance }
    }
  }

  return best?.player ?? null
}
