import { useEffect, useRef, useState, type MouseEvent } from 'react'
import { clientToWorldPoint, findNearestSelectablePlayer } from '../../lib/worldLogic'
import type { TerrainTile, WorldConfig, WorldPlayer } from '../../types/world'

type WorldCanvasProps = {
  world: WorldConfig
  terrain: TerrainTile[]
  players: WorldPlayer[]
  selectedPlayerId: string | null
  onPlayerClick: (player: WorldPlayer | null) => void
}

const PLAYER_RADIUS_RATIO = 0.28
const VIEWPORT_TILES_W = 24
const VIEWPORT_TILES_H = 16
const SMOOTHING_STIFFNESS = 16
const MAX_FRAME_DT_SEC = 0.1
const SNAP_DISTANCE_TILES = 3

export function WorldCanvas({
  world,
  terrain,
  players,
  selectedPlayerId,
  onPlayerClick,
}: WorldCanvasProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const cameraRef = useRef({ x: 0, y: 0 })
  const smoothedPositionsRef = useRef<Map<string, { x: number; y: number }>>(new Map())
  const lastFrameTimeRef = useRef<number | null>(null)
  const [hoveredPlayerId, setHoveredPlayerId] = useState<string | null>(null)
  const [frameTimeMs, setFrameTimeMs] = useState(0)

  useEffect(() => {
    let rafID = 0
    const loop = (ts: number) => {
      setFrameTimeMs(ts)
      rafID = requestAnimationFrame(loop)
    }
    rafID = requestAnimationFrame(loop)
    return () => {
      cancelAnimationFrame(rafID)
      lastFrameTimeRef.current = null
    }
  }, [])

  const toWorldCoordinates = (clientX: number, clientY: number): { x: number; y: number } | null => {
    const canvas = canvasRef.current
    if (!canvas) {
      return null
    }
    const rect = canvas.getBoundingClientRect()
    return clientToWorldPoint(
      clientX,
      clientY,
      { left: rect.left, top: rect.top, width: rect.width, height: rect.height },
      { width: canvas.width, height: canvas.height },
      cameraRef.current,
    )
  }

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) {
      return
    }

    const ctx = canvas.getContext('2d')
    if (!ctx) {
      return
    }
    ctx.imageSmoothingEnabled = false

    const worldWidthPx = world.width * world.tileSize
    const worldHeightPx = world.height * world.tileSize
    const viewportWidthPx = VIEWPORT_TILES_W * world.tileSize
    const viewportHeightPx = VIEWPORT_TILES_H * world.tileSize
    canvas.width = viewportWidthPx
    canvas.height = viewportHeightPx

    const now = frameTimeMs > 0 ? frameTimeMs : performance.now()
    const prev = lastFrameTimeRef.current ?? now
    let dtSec = (now - prev) / 1000
    if (!Number.isFinite(dtSec) || dtSec < 0) {
      dtSec = 0
    }
    if (dtSec > MAX_FRAME_DT_SEC) {
      dtSec = MAX_FRAME_DT_SEC
    }
    lastFrameTimeRef.current = now
    const smoothFactor = 1 - Math.exp(-SMOOTHING_STIFFNESS * dtSec)

    const byID = smoothedPositionsRef.current
    const activeIDs = new Set(players.map((player) => player.id))
    for (const id of Array.from(byID.keys())) {
      if (!activeIDs.has(id)) {
        byID.delete(id)
      }
    }
    for (const player of players) {
      const target = player.renderPosition ?? player.position
      const current = byID.get(player.id)
      if (!current) {
        byID.set(player.id, { x: target.x, y: target.y })
        continue
      }
      const dx = target.x - current.x
      const dy = target.y - current.y
      if (Math.hypot(dx, dy) > SNAP_DISTANCE_TILES) {
        byID.set(player.id, { x: target.x, y: target.y })
        continue
      }
      byID.set(player.id, {
        x: current.x + dx * smoothFactor,
        y: current.y + dy * smoothFactor,
      })
    }

    const selfPlayer = players.find((player) => player.isSelf)
    const followPosition =
      (selfPlayer ? byID.get(selfPlayer.id) : undefined) ??
      selfPlayer?.renderPosition ??
      selfPlayer?.position ??
      { x: world.width / 2, y: world.height / 2 }
    const targetCenterX = (followPosition.x + 0.5) * world.tileSize
    const targetCenterY = (followPosition.y + 0.5) * world.tileSize
    const unclampedCameraX = targetCenterX - viewportWidthPx / 2
    const unclampedCameraY = targetCenterY - viewportHeightPx / 2
    const maxCameraX = Math.max(worldWidthPx - viewportWidthPx, 0)
    const maxCameraY = Math.max(worldHeightPx - viewportHeightPx, 0)
    const cameraX = Math.min(Math.max(unclampedCameraX, 0), maxCameraX)
    const cameraY = Math.min(Math.max(unclampedCameraY, 0), maxCameraY)
    cameraRef.current = { x: cameraX, y: cameraY }

    ctx.clearRect(0, 0, viewportWidthPx, viewportHeightPx)
    ctx.fillStyle = '#285f31'
    ctx.fillRect(0, 0, viewportWidthPx, viewportHeightPx)

    for (const tile of terrain) {
      const tileX = tile.x * world.tileSize
      const tileY = tile.y * world.tileSize
      const screenX = tileX - cameraX
      const screenY = tileY - cameraY
      if (screenX + world.tileSize < 0 || screenY + world.tileSize < 0) {
        continue
      }
      if (screenX > viewportWidthPx || screenY > viewportHeightPx) {
        continue
      }

      let baseColor = '#4d8f3f'
      if (tile.type === 'path') baseColor = '#b68c59'
      if (tile.type === 'tall_grass') baseColor = '#3e7e35'
      if (tile.type === 'tree') baseColor = '#2f6d32'
      if (tile.type === 'flower') baseColor = '#4d8f3f'
      if (tile.type === 'rock') baseColor = '#4d8f3f'
      if (tile.type === 'water') baseColor = '#2f7ebf'

      // Tile base and 2.5D bevel.
      ctx.fillStyle = baseColor
      ctx.fillRect(screenX, screenY, world.tileSize, world.tileSize)
      ctx.fillStyle = 'rgba(255,255,255,0.12)'
      ctx.fillRect(screenX, screenY, world.tileSize, 2)
      ctx.fillRect(screenX, screenY, 2, world.tileSize)
      ctx.fillStyle = 'rgba(0,0,0,0.16)'
      ctx.fillRect(screenX, screenY + world.tileSize - 2, world.tileSize, 2)
      ctx.fillRect(screenX + world.tileSize - 2, screenY, 2, world.tileSize)

      if (tile.type === 'path') {
        ctx.fillStyle = '#9a7549'
        for (let i = 0; i < 5; i += 1) {
          const px = screenX + 3 + ((i * 5) % (world.tileSize - 6))
          const py = screenY + 5 + ((i * 7) % (world.tileSize - 10))
          ctx.fillRect(px, py, 3, 2)
        }
      } else if (tile.type === 'tall_grass') {
        ctx.fillStyle = '#7ccf66'
        ctx.fillRect(screenX + 6, screenY + 7, 2, world.tileSize - 11)
        ctx.fillRect(screenX + 13, screenY + 5, 2, world.tileSize - 8)
        ctx.fillRect(screenX + 20, screenY + 8, 2, world.tileSize - 12)
      } else if (tile.type === 'tree') {
        ctx.fillStyle = '#5b3922'
        ctx.fillRect(screenX + world.tileSize / 2 - 2, screenY + world.tileSize / 2, 4, world.tileSize / 2 - 2)
        ctx.fillStyle = '#2f7a35'
        ctx.fillRect(screenX + 5, screenY + 4, world.tileSize - 10, 8)
        ctx.fillRect(screenX + 3, screenY + 10, world.tileSize - 6, 7)
        ctx.fillStyle = '#245728'
        ctx.fillRect(screenX + 4, screenY + 15, world.tileSize - 8, 6)
      } else if (tile.type === 'flower') {
        ctx.fillStyle = '#ffd166'
        ctx.fillRect(screenX + world.tileSize / 2 - 1, screenY + world.tileSize / 2 - 1, 2, 2)
        ctx.fillStyle = '#ff6b9a'
        ctx.fillRect(screenX + world.tileSize / 2 - 5, screenY + world.tileSize / 2 - 1, 2, 2)
        ctx.fillRect(screenX + world.tileSize / 2 + 3, screenY + world.tileSize / 2 - 1, 2, 2)
        ctx.fillRect(screenX + world.tileSize / 2 - 1, screenY + world.tileSize / 2 - 5, 2, 2)
        ctx.fillRect(screenX + world.tileSize / 2 - 1, screenY + world.tileSize / 2 + 3, 2, 2)
      } else if (tile.type === 'rock') {
        ctx.fillStyle = '#7e8b8f'
        ctx.fillRect(screenX + 7, screenY + 10, world.tileSize - 14, 8)
        ctx.fillStyle = '#a8b2b5'
        ctx.fillRect(screenX + 9, screenY + 11, world.tileSize - 18, 2)
      } else if (tile.type === 'water') {
        ctx.fillStyle = '#78c1f5'
        ctx.fillRect(screenX + 4, screenY + 8, world.tileSize - 8, 2)
        ctx.fillRect(screenX + 6, screenY + 14, world.tileSize - 12, 2)
        ctx.fillRect(screenX + 5, screenY + 20, world.tileSize - 10, 1)
      }
    }

    ctx.strokeStyle = 'rgba(12, 32, 18, 0.25)'
    ctx.lineWidth = 1
    for (let x = 0; x <= worldWidthPx; x += world.tileSize) {
      const screenX = x - cameraX
      if (screenX < 0 || screenX > viewportWidthPx) {
        continue
      }
      ctx.beginPath()
      ctx.moveTo(screenX, 0)
      ctx.lineTo(screenX, viewportHeightPx)
      ctx.stroke()
    }
    for (let y = 0; y <= worldHeightPx; y += world.tileSize) {
      const screenY = y - cameraY
      if (screenY < 0 || screenY > viewportHeightPx) {
        continue
      }
      ctx.beginPath()
      ctx.moveTo(0, screenY)
      ctx.lineTo(viewportWidthPx, screenY)
      ctx.stroke()
    }

    for (const player of players) {
      const drawPosition = byID.get(player.id) ?? player.renderPosition ?? player.position
      const centerX = (drawPosition.x + 0.5) * world.tileSize - cameraX
      const centerY = (drawPosition.y + 0.5) * world.tileSize - cameraY
      if (centerX < -world.tileSize || centerY < -world.tileSize) {
        continue
      }
      if (centerX > viewportWidthPx + world.tileSize || centerY > viewportHeightPx + world.tileSize) {
        continue
      }
      const radius = world.tileSize * PLAYER_RADIUS_RATIO
      const spriteW = Math.max(8, Math.floor(radius * 1.9))
      const spriteH = Math.max(10, Math.floor(radius * 2.2))
      const spriteX = Math.round(centerX - spriteW / 2)
      const spriteY = Math.round(centerY - spriteH / 2)

      // Pixel-style shadow and body.
      ctx.fillStyle = 'rgba(12, 24, 16, 0.45)'
      ctx.fillRect(spriteX + 1, spriteY + spriteH - 1, spriteW - 2, 3)
      ctx.fillStyle = '#f8fafc'
      ctx.fillRect(spriteX - 1, spriteY - 1, spriteW + 2, spriteH + 2)
      ctx.fillStyle = player.color
      ctx.fillRect(spriteX, spriteY, spriteW, spriteH)
      ctx.fillStyle = 'rgba(255,255,255,0.22)'
      ctx.fillRect(spriteX + 1, spriteY + 1, spriteW - 2, 2)
      ctx.fillStyle = 'rgba(0,0,0,0.25)'
      ctx.fillRect(spriteX + 1, spriteY + spriteH - 3, spriteW - 2, 2)

      if (player.isSelf) {
        ctx.strokeStyle = '#38bdf8'
        ctx.lineWidth = 2
        ctx.strokeRect(spriteX - 4, spriteY - 4, spriteW + 8, spriteH + 8)
      }

      if (hoveredPlayerId === player.id) {
        ctx.strokeStyle = '#ffffff'
        ctx.lineWidth = 1.5
        ctx.strokeRect(spriteX - 5, spriteY - 5, spriteW + 10, spriteH + 10)
      }

      const isSelected = selectedPlayerId === player.id
      if (isSelected) {
        ctx.strokeStyle = '#f59e0b'
        ctx.lineWidth = 2.5
        ctx.strokeRect(spriteX - 6, spriteY - 6, spriteW + 12, spriteH + 12)
      }

      const label = player.isSelf ? 'You' : player.username
      ctx.font = '12px Trebuchet MS, sans-serif'
      const labelWidth = ctx.measureText(label).width
      const boxWidth = labelWidth + 10
      const boxHeight = 16
      const boxX = centerX - boxWidth / 2
      const boxY = centerY - radius - 20
      ctx.fillStyle = 'rgba(10, 18, 33, 0.8)'
      ctx.fillRect(boxX, boxY, boxWidth, boxHeight)
      ctx.strokeStyle = 'rgba(148, 163, 184, 0.7)'
      ctx.lineWidth = 1
      ctx.strokeRect(boxX, boxY, boxWidth, boxHeight)
      ctx.fillStyle = '#f8fafc'
      ctx.fillText(label, boxX + 5, boxY + 11.5)
    }
  }, [frameTimeMs, hoveredPlayerId, players, selectedPlayerId, terrain, world])

  const findNearestPlayer = (clientX: number, clientY: number): WorldPlayer | null => {
    const worldPoint = toWorldCoordinates(clientX, clientY)
    if (!worldPoint) {
      return null
    }
    const smoothedPlayers = players.map((player) => {
      const smoothed = smoothedPositionsRef.current.get(player.id)
      if (!smoothed) {
        return player
      }
      return {
        ...player,
        renderPosition: smoothed,
      }
    })
    return findNearestSelectablePlayer(smoothedPlayers, worldPoint, world.tileSize)
  }

  const handleCanvasClick = (event: MouseEvent<HTMLCanvasElement>) => {
    onPlayerClick(findNearestPlayer(event.clientX, event.clientY))
  }

  const handleCanvasMouseMove = (event: MouseEvent<HTMLCanvasElement>) => {
    const player = findNearestPlayer(event.clientX, event.clientY)
    setHoveredPlayerId(player?.id ?? null)
  }

  const handleCanvasMouseLeave = () => {
    setHoveredPlayerId(null)
  }

  return (
    <canvas
      ref={canvasRef}
      className="world-canvas"
      onClick={handleCanvasClick}
      onMouseMove={handleCanvasMouseMove}
      onMouseLeave={handleCanvasMouseLeave}
      style={{ cursor: hoveredPlayerId ? 'pointer' : 'default' }}
      aria-label="world map"
    />
  )
}
