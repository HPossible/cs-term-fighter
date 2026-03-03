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
  const pathY1 = Math.floor(world.height * 0.35)
  const pathY2 = Math.floor(world.height * 0.36)
  const pathY3 = Math.floor(world.height * 0.58)
  const pathX1 = Math.floor(world.width * 0.4)
  const pathX2 = Math.floor(world.width * 0.41)

  const forestA = {
    x1: Math.floor(world.width * 0.04),
    x2: Math.floor(world.width * 0.24),
    y1: Math.floor(world.height * 0.05),
    y2: Math.floor(world.height * 0.3),
  }
  const forestB = {
    x1: Math.floor(world.width * 0.5),
    x2: Math.floor(world.width * 0.77),
    y1: Math.floor(world.height * 0.57),
    y2: Math.floor(world.height * 0.92),
  }
  const forestC = {
    x1: Math.floor(world.width * 0.07),
    x2: Math.floor(world.width * 0.3),
    y1: Math.floor(world.height * 0.48),
    y2: Math.floor(world.height * 0.9),
  }

  const grassFieldA = {
    x1: Math.floor(world.width * 0.3),
    x2: Math.floor(world.width * 0.52),
    y1: Math.floor(world.height * 0.07),
    y2: Math.floor(world.height * 0.34),
  }
  const grassFieldB = {
    x1: Math.floor(world.width * 0.32),
    x2: Math.floor(world.width * 0.6),
    y1: Math.floor(world.height * 0.66),
    y2: Math.floor(world.height * 0.94),
  }
  const grassFieldC = {
    x1: Math.floor(world.width * 0.67),
    x2: Math.floor(world.width * 0.95),
    y1: Math.floor(world.height * 0.24),
    y2: Math.floor(world.height * 0.66),
  }

  for (let y = 0; y < world.height; y += 1) {
    for (let x = 0; x < world.width; x += 1) {
      let type: TileType = 'grass'

      const onMainPath =
        y === pathY1 || y === pathY2 || y === pathY3 || x === pathX1 || x === pathX2
      const primaryRiverCenter = Math.floor(world.width * 0.64 + Math.sin(y * 0.065) * 9)
      const primaryRiverWidth = 3 + ((y + Math.floor(world.height * 0.18)) % 2)
      const onPrimaryRiver =
        x >= primaryRiverCenter - primaryRiverWidth && x <= primaryRiverCenter + primaryRiverWidth

      const secondaryRiverCenter = Math.floor(world.width * 0.2 + Math.sin(y * 0.09 + 1.3) * 7)
      const onSecondaryRiver = x >= secondaryRiverCenter - 2 && x <= secondaryRiverCenter + 2

      const crossRiverCenterY = Math.floor(world.height * 0.22 + Math.sin(x * 0.055 + 0.7) * 4)
      const onCrossRiver = y >= crossRiverCenterY - 1 && y <= crossRiverCenterY + 1

      const onRiver = onPrimaryRiver || onSecondaryRiver || onCrossRiver
      const onForestBlockA = x >= forestA.x1 && x <= forestA.x2 && y >= forestA.y1 && y <= forestA.y2
      const onForestBlockB = x >= forestB.x1 && x <= forestB.x2 && y >= forestB.y1 && y <= forestB.y2
      const onForestBlockC = x >= forestC.x1 && x <= forestC.x2 && y >= forestC.y1 && y <= forestC.y2
      const onForestTrailA =
        onForestBlockA &&
        (y === Math.floor((forestA.y1 + forestA.y2) / 2) ||
          x === Math.floor((forestA.x1 + forestA.x2) / 2) ||
          (x >= forestA.x1 + 3 && x <= forestA.x2 - 3 && y === forestA.y1 + 3))
      const onForestTrailB =
        onForestBlockB &&
        (y === Math.floor((forestB.y1 + forestB.y2) / 2) ||
          x === Math.floor((forestB.x1 + forestB.x2) / 2) ||
          (x >= forestB.x1 + 4 && x <= forestB.x2 - 4 && y === forestB.y2 - 4))
      const onForestTrailC =
        onForestBlockC &&
        (y === Math.floor((forestC.y1 + forestC.y2) / 2) ||
          x === Math.floor((forestC.x1 + forestC.x2) / 2) ||
          (x >= forestC.x1 + 3 && x <= forestC.x2 - 3 && y === forestC.y2 - 5))
      const inForest = onForestBlockA || onForestBlockB || onForestBlockC
      const onForestTrail = onForestTrailA || onForestTrailB || onForestTrailC
      const onGrassFieldA = x >= grassFieldA.x1 && x <= grassFieldA.x2 && y >= grassFieldA.y1 && y <= grassFieldA.y2
      const onGrassFieldB = x >= grassFieldB.x1 && x <= grassFieldB.x2 && y >= grassFieldB.y1 && y <= grassFieldB.y2
      const onGrassFieldC = x >= grassFieldC.x1 && x <= grassFieldC.x2 && y >= grassFieldC.y1 && y <= grassFieldC.y2
      const onLargeGrassField = onGrassFieldA || onGrassFieldB || onGrassFieldC
      const onFieldClearing = onLargeGrassField && ((x + y) % 11 === 0 || (x % 9 === 0 && y % 7 === 0))
      const onAnyPath = onMainPath || onForestTrail
      const onBridge = onRiver && (
        Math.abs(y - pathY1) <= 1 ||
        Math.abs(y - pathY2) <= 1 ||
        Math.abs(y - pathY3) <= 1 ||
        Math.abs(x - pathX1) <= 1 ||
        Math.abs(x - pathX2) <= 1 ||
        onForestTrail
      )
      const pondCenterX = Math.floor(world.width * 0.84)
      const pondCenterY = Math.floor(world.height * 0.78)
      const pondRadius = Math.max(4, Math.floor(Math.min(world.width, world.height) * 0.065))
      const pondDx = x - pondCenterX
      const pondDy = y - pondCenterY
      const onPond = pondDx * pondDx + pondDy * pondDy <= pondRadius * pondRadius

      if (onBridge) {
        type = 'bridge'
      } else if (onAnyPath) {
        type = 'path'
      } else if (onRiver || onPond) {
        type = 'water'
      } else if (onLargeGrassField && !onFieldClearing) {
        type = 'tall_grass'
      } else if (inForest && (x + y) % 3 === 0 && !onPond) {
        type = 'tree'
      } else if (inForest && (x * 7 + y * 9) % 8 === 0 && !onPond) {
        type = 'tall_grass'
      } else if ((x * 7 + y * 11) % 13 === 0) {
        type = 'tall_grass'
      } else if ((x * 5 + y * 3) % 23 === 0) {
        type = 'flower'
      } else if (
        (x > Math.floor(world.width * 0.78) && (x * 9 + y * 5) % 5 === 0) ||
        (x < Math.floor(world.width * 0.12) && y > Math.floor(world.height * 0.62) && (x * 11 + y * 3) % 4 === 0)
      ) {
        type = 'rock'
      } else if ((x * 13 + y * 17) % 43 === 0) {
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
