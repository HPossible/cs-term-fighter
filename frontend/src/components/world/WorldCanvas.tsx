import { useEffect, useRef, type MouseEvent } from 'react'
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

export function WorldCanvas({
  world,
  terrain,
  players,
  selectedPlayerId,
  onPlayerClick,
}: WorldCanvasProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const cameraRef = useRef({ x: 0, y: 0 })

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) {
      return
    }

    const ctx = canvas.getContext('2d')
    if (!ctx) {
      return
    }

    const worldWidthPx = world.width * world.tileSize
    const worldHeightPx = world.height * world.tileSize
    const viewportWidthPx = VIEWPORT_TILES_W * world.tileSize
    const viewportHeightPx = VIEWPORT_TILES_H * world.tileSize
    canvas.width = viewportWidthPx
    canvas.height = viewportHeightPx

    const selfPlayer = players.find((player) => player.isSelf)
    const followPosition = selfPlayer?.renderPosition ?? selfPlayer?.position ?? { x: world.width / 2, y: world.height / 2 }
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
    ctx.fillStyle = '#2f6e34'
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

      if (tile.type === 'path') {
        ctx.fillStyle = '#b68c59'
        ctx.fillRect(screenX, screenY, world.tileSize, world.tileSize)
      } else if (tile.type === 'tall_grass') {
        ctx.fillStyle = '#3e7e35'
        ctx.fillRect(screenX, screenY, world.tileSize, world.tileSize)
        ctx.strokeStyle = '#7ccf66'
        ctx.lineWidth = 1.2
        ctx.beginPath()
        ctx.moveTo(screenX + 6, screenY + world.tileSize - 5)
        ctx.lineTo(screenX + 10, screenY + 6)
        ctx.moveTo(screenX + 13, screenY + world.tileSize - 4)
        ctx.lineTo(screenX + 15, screenY + 8)
        ctx.moveTo(screenX + 20, screenY + world.tileSize - 6)
        ctx.lineTo(screenX + 22, screenY + 9)
        ctx.stroke()
      } else if (tile.type === 'tree') {
        ctx.fillStyle = '#2f6d32'
        ctx.fillRect(screenX, screenY, world.tileSize, world.tileSize)
        ctx.fillStyle = '#5b3922'
        ctx.fillRect(screenX + world.tileSize / 2 - 2, screenY + world.tileSize / 2, 4, world.tileSize / 2 - 2)
        ctx.beginPath()
        ctx.arc(
          screenX + world.tileSize / 2,
          screenY + world.tileSize / 2 - 2,
          world.tileSize * 0.28,
          0,
          Math.PI * 2,
        )
        ctx.fillStyle = '#245728'
        ctx.fill()
      } else if (tile.type === 'flower') {
        ctx.fillStyle = '#4d8f3f'
        ctx.fillRect(screenX, screenY, world.tileSize, world.tileSize)
        ctx.fillStyle = '#ffd166'
        ctx.beginPath()
        ctx.arc(screenX + world.tileSize / 2, screenY + world.tileSize / 2, 2.5, 0, Math.PI * 2)
        ctx.fill()
        ctx.fillStyle = '#ff6b9a'
        ctx.beginPath()
        ctx.arc(screenX + world.tileSize / 2 - 4, screenY + world.tileSize / 2, 2, 0, Math.PI * 2)
        ctx.arc(screenX + world.tileSize / 2 + 4, screenY + world.tileSize / 2, 2, 0, Math.PI * 2)
        ctx.arc(screenX + world.tileSize / 2, screenY + world.tileSize / 2 - 4, 2, 0, Math.PI * 2)
        ctx.arc(screenX + world.tileSize / 2, screenY + world.tileSize / 2 + 4, 2, 0, Math.PI * 2)
        ctx.fill()
      } else if (tile.type === 'rock') {
        ctx.fillStyle = '#4d8f3f'
        ctx.fillRect(screenX, screenY, world.tileSize, world.tileSize)
        ctx.fillStyle = '#7e8b8f'
        ctx.beginPath()
        ctx.ellipse(
          screenX + world.tileSize / 2,
          screenY + world.tileSize / 2,
          world.tileSize * 0.3,
          world.tileSize * 0.2,
          0,
          0,
          Math.PI * 2,
        )
        ctx.fill()
      } else if (tile.type === 'water') {
        ctx.fillStyle = '#2f7ebf'
        ctx.fillRect(screenX, screenY, world.tileSize, world.tileSize)
        ctx.strokeStyle = '#78c1f5'
        ctx.lineWidth = 1
        ctx.beginPath()
        ctx.moveTo(screenX + 4, screenY + world.tileSize / 2)
        ctx.quadraticCurveTo(
          screenX + world.tileSize / 2,
          screenY + world.tileSize / 2 - 4,
          screenX + world.tileSize - 4,
          screenY + world.tileSize / 2,
        )
        ctx.stroke()
      } else {
        ctx.fillStyle = '#4d8f3f'
        ctx.fillRect(screenX, screenY, world.tileSize, world.tileSize)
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
      const drawPosition = player.renderPosition ?? player.position
      const centerX = (drawPosition.x + 0.5) * world.tileSize - cameraX
      const centerY = (drawPosition.y + 0.5) * world.tileSize - cameraY
      if (centerX < -world.tileSize || centerY < -world.tileSize) {
        continue
      }
      if (centerX > viewportWidthPx + world.tileSize || centerY > viewportHeightPx + world.tileSize) {
        continue
      }
      const radius = world.tileSize * PLAYER_RADIUS_RATIO

      ctx.beginPath()
      ctx.arc(centerX, centerY, radius, 0, Math.PI * 2)
      ctx.fillStyle = player.color
      ctx.fill()

      const isSelected = selectedPlayerId === player.id
      if (isSelected) {
        ctx.beginPath()
        ctx.arc(centerX, centerY, radius + 5, 0, Math.PI * 2)
        ctx.strokeStyle = '#f59e0b'
        ctx.lineWidth = 2
        ctx.stroke()
      }
    }
  }, [players, selectedPlayerId, terrain, world])

  const handleCanvasClick = (event: MouseEvent<HTMLCanvasElement>) => {
    const canvas = canvasRef.current
    if (!canvas) {
      return
    }

    const rect = canvas.getBoundingClientRect()
    const clickX = event.clientX - rect.left
    const clickY = event.clientY - rect.top
    const worldClickX = clickX + cameraRef.current.x
    const worldClickY = clickY + cameraRef.current.y
    const maxDistance = world.tileSize * 0.45

    let pickedPlayer: WorldPlayer | null = null
    for (const player of players) {
      const drawPosition = player.renderPosition ?? player.position
      const centerX = (drawPosition.x + 0.5) * world.tileSize
      const centerY = (drawPosition.y + 0.5) * world.tileSize
      const distX = centerX - worldClickX
      const distY = centerY - worldClickY
      const distance = Math.hypot(distX, distY)
      if (distance <= maxDistance) {
        pickedPlayer = player
        break
      }
    }

    onPlayerClick(pickedPlayer)
  }

  return (
    <canvas
      ref={canvasRef}
      className="world-canvas"
      onClick={handleCanvasClick}
      aria-label="world map"
    />
  )
}
