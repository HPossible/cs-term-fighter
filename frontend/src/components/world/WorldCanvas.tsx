import { useEffect, useRef, useState, type MouseEvent } from 'react'
import { clientToWorldPoint, findNearestSelectablePlayer } from '../../lib/worldLogic'
import type { TerrainTile, WorldConfig, WorldEncounter, WorldPlayer } from '../../types/world'

type WorldCanvasProps = {
  world: WorldConfig
  terrain: TerrainTile[]
  players: WorldPlayer[]
  encounters: WorldEncounter[]
  selectedPlayerId: string | null
  onPlayerClick: (player: WorldPlayer | null) => void
}

const PLAYER_RADIUS_RATIO = 0.28

const SMOOTHING_STIFFNESS = 16
const MAX_FRAME_DT_SEC = 0.1
const SNAP_DISTANCE_TILES = 3

export function WorldCanvas({
  world,
  terrain,
  players,
  encounters,
  selectedPlayerId,
  onPlayerClick,
}: WorldCanvasProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const cameraRef = useRef({ x: 0, y: 0 })
  const animationFrameRef = useRef(0)
  const [viewportSize, setViewportSize] = useState({ width: 0, height: 0 })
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
    if (!canvas) return null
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
    if (!canvas) return
    const container = canvas.parentElement
    if (!container) return

    const updateViewport = () => {
      const rect = container.getBoundingClientRect()
      setViewportSize({
        width: Math.max(320, Math.floor(rect.width)),
        height: Math.max(280, Math.floor(rect.height)),
      })
    }

    updateViewport()
    const observer = new ResizeObserver(updateViewport)
    observer.observe(container)

    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return

    const ctx = canvas.getContext('2d')
    if (!ctx) return
    ctx.imageSmoothingEnabled = false

    const worldWidthPx = world.width * world.tileSize
    const worldHeightPx = world.height * world.tileSize
    const viewportWidthPx = viewportSize.width
    const viewportHeightPx = viewportSize.height
    if (viewportWidthPx <= 0 || viewportHeightPx <= 0) return

    // Set canvas size ONCE per resize (not every frame)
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

    const terrainByTile = new Map(terrain.map((tile) => [`${tile.x},${tile.y}`, tile.type]))

    const drawTallGrassForeground = (
      timestamp: number,
      tile: TerrainTile,
      screenX: number,
      screenY: number,
      selfRenderPosition: { x: number; y: number },
      selfMoving: boolean,
    ) => {
      const dx = tile.x + 0.5 - selfRenderPosition.x
      const dy = tile.y + 0.5 - selfRenderPosition.y
      const distance = Math.hypot(dx, dy)
      const interaction = Math.max(0, 1 - distance / 2.2)
      const brushWave = Math.sin(timestamp * 0.03 + tile.x * 0.85 + tile.y * 0.5)
      const directionalPush = interaction > 0 ? Math.sign(dx || 1) * interaction * 1.8 : 0
      const sway = selfMoving ? brushWave * interaction * 3 + directionalPush : 0

      ctx.fillStyle = '#8de071'
      ctx.fillRect(screenX + 5 + sway, screenY + 12, 2, world.tileSize - 14)
      ctx.fillRect(screenX + 11 + sway * 0.8, screenY + 9, 2, world.tileSize - 11)
      ctx.fillRect(screenX + 17 + sway * 1.1, screenY + 11, 2, world.tileSize - 13)
      ctx.fillStyle = 'rgba(32, 86, 38, 0.46)'
      ctx.fillRect(screenX + 3 + sway * 0.4, screenY + world.tileSize - 7, world.tileSize - 6, 6)
    }

    const renderFrame = (timestamp: number) => {
      // --- smoothing dt ---
      const prev = lastFrameTimeRef.current ?? timestamp
      let dtSec = (timestamp - prev) / 1000
      if (!Number.isFinite(dtSec) || dtSec < 0) dtSec = 0
      if (dtSec > MAX_FRAME_DT_SEC) dtSec = MAX_FRAME_DT_SEC
      lastFrameTimeRef.current = timestamp
      const smoothFactor = 1 - Math.exp(-SMOOTHING_STIFFNESS * dtSec)

      // --- update smoothed positions ---
      const byID = smoothedPositionsRef.current
      const activeIDs = new Set(players.map((p) => p.id))
      for (const id of Array.from(byID.keys())) {
        if (!activeIDs.has(id)) byID.delete(id)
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
        byID.set(player.id, { x: current.x + dx * smoothFactor, y: current.y + dy * smoothFactor })
      }

      // --- camera follow (smoothed self if available) ---
      const selfPlayer = players.find((p) => p.isSelf)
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

      // self movement hint (for grass sway)
      const selfTarget = selfPlayer?.renderPosition ?? selfPlayer?.position
      const selfMoving =
        !!selfPlayer &&
        !!selfTarget &&
        Math.hypot(selfTarget.x - followPosition.x, selfTarget.y - followPosition.y) > 0.01

      // --- draw ---
      ctx.clearRect(0, 0, viewportWidthPx, viewportHeightPx)
      ctx.fillStyle = '#285f31'
      ctx.fillRect(0, 0, viewportWidthPx, viewportHeightPx)

      const visibleTallGrass: Array<{ tile: TerrainTile; screenX: number; screenY: number }> = []

      for (const tile of terrain) {
        const tileX = tile.x * world.tileSize
        const tileY = tile.y * world.tileSize
        const screenX = tileX - cameraX
        const screenY = tileY - cameraY

        if (screenX + world.tileSize < 0 || screenY + world.tileSize < 0) continue
        if (screenX > viewportWidthPx || screenY > viewportHeightPx) continue

        let baseColor = '#4d8f3f'
        if (tile.type === 'path') baseColor = '#b68c59'
        if (tile.type === 'tall_grass') baseColor = '#3e7e35'
        if (tile.type === 'tree') baseColor = '#2f6d32'
        if (tile.type === 'flower') baseColor = '#4d8f3f'
        if (tile.type === 'rock') baseColor = '#4d8f3f'
        if (tile.type === 'water') baseColor = '#2f7ebf'
        if (tile.type === 'bridge') baseColor = '#9a6b37'

        ctx.fillStyle = baseColor
        ctx.fillRect(screenX, screenY, world.tileSize, world.tileSize)

        // tile bevel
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
          ctx.fillStyle = '#4ca646'
          ctx.fillRect(screenX + 3, screenY + 4, world.tileSize - 6, 4)
          visibleTallGrass.push({ tile, screenX, screenY })
        } else if (tile.type === 'tree') {
          ctx.fillStyle = '#5b3922'
          ctx.fillRect(
            screenX + world.tileSize / 2 - 2,
            screenY + world.tileSize / 2,
            4,
            world.tileSize / 2 - 2,
          )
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
        } else if (tile.type === 'bridge') {
          ctx.fillStyle = '#7b4f25'
          ctx.fillRect(screenX + 3, screenY + 6, world.tileSize - 6, world.tileSize - 12)
          ctx.fillStyle = '#b8854d'
          ctx.fillRect(screenX + 4, screenY + 8, world.tileSize - 8, 2)
          ctx.fillRect(screenX + 4, screenY + 13, world.tileSize - 8, 2)
          ctx.fillRect(screenX + 4, screenY + 18, world.tileSize - 8, 2)
          ctx.fillStyle = '#5f3b1a'
          ctx.fillRect(screenX + 2, screenY + 5, 2, world.tileSize - 10)
          ctx.fillRect(screenX + world.tileSize - 4, screenY + 5, 2, world.tileSize - 10)
        }
      }

      // grid (from main)
      ctx.strokeStyle = 'rgba(12, 32, 18, 0.25)'
      ctx.lineWidth = 1
      for (let x = 0; x <= worldWidthPx; x += world.tileSize) {
        const sx = x - cameraX
        if (sx < 0 || sx > viewportWidthPx) continue
        ctx.beginPath()
        ctx.moveTo(sx, 0)
        ctx.lineTo(sx, viewportHeightPx)
        ctx.stroke()
      }
      for (let y = 0; y <= worldHeightPx; y += world.tileSize) {
        const sy = y - cameraY
        if (sy < 0 || sy > viewportHeightPx) continue
        ctx.beginPath()
        ctx.moveTo(0, sy)
        ctx.lineTo(viewportWidthPx, sy)
        ctx.stroke()
      }

      // encounters
      for (const encounter of encounters) {
        const centerX = (encounter.tile.x + 0.5) * world.tileSize - cameraX
        const centerY = (encounter.tile.y + 0.5) * world.tileSize - cameraY
        if (centerX < -world.tileSize || centerY < -world.tileSize) continue
        if (centerX > viewportWidthPx + world.tileSize || centerY > viewportHeightPx + world.tileSize) continue

        const markerSize = Math.max(8, Math.floor(world.tileSize * 0.55))
        const markerX = Math.round(centerX - markerSize / 2)
        const markerY = Math.round(centerY - markerSize / 2)
        const markerColor = encounterColorFromSpecies(encounter.species)

        ctx.fillStyle = 'rgba(11, 24, 14, 0.55)'
        ctx.fillRect(markerX + 1, markerY + markerSize - 1, markerSize - 2, 3)

        ctx.fillStyle = markerColor
        ctx.fillRect(markerX + 1, markerY + 2, markerSize - 2, markerSize - 4)
        ctx.fillStyle = 'rgba(255,255,255,0.28)'
        ctx.fillRect(markerX + 2, markerY + 3, markerSize - 4, 2)
        ctx.strokeStyle = '#132218'
        ctx.lineWidth = 1.5
        ctx.strokeRect(markerX + 0.5, markerY + 1.5, markerSize - 1, markerSize - 3)

        const speciesLabel = encounter.species.slice(0, 3).toUpperCase()
        ctx.font = '10px "Press Start 2P", "VT323", "Lucida Console", monospace'
        const labelWidth = ctx.measureText(speciesLabel).width
        const labelX = centerX - labelWidth / 2
        const labelY = markerY - 4
        ctx.fillStyle = 'rgba(10, 18, 33, 0.82)'
        ctx.fillRect(labelX - 3, labelY - 9, labelWidth + 6, 10)
        ctx.fillStyle = '#f8fafc'
        ctx.fillText(speciesLabel, labelX, labelY - 1)
      }

      // players (use smoothed draw position)
      for (const player of players) {
        const drawPosition = byID.get(player.id) ?? player.renderPosition ?? player.position
        const centerX = (drawPosition.x + 0.5) * world.tileSize - cameraX
        const centerY = (drawPosition.y + 0.5) * world.tileSize - cameraY
        if (centerX < -world.tileSize || centerY < -world.tileSize) continue
        if (centerX > viewportWidthPx + world.tileSize || centerY > viewportHeightPx + world.tileSize) continue

        const radius = world.tileSize * PLAYER_RADIUS_RATIO
        const spriteSize = Math.max(10, Math.floor(radius * 2.2))
        const spriteX = Math.round(centerX - spriteSize / 2)
        const spriteY = Math.round(centerY - spriteSize / 2)

        const tileType = terrainByTile.get(`${Math.floor(drawPosition.x)},${Math.floor(drawPosition.y)}`)
        const inTallGrass = tileType === 'tall_grass'
        const bodyHeight = inTallGrass ? Math.floor(spriteSize * 0.72) : spriteSize

        if (player.isSelf) {
          const px = Math.max(2, Math.floor(world.tileSize * 0.12))
          const cx = Math.round(centerX)
          const cy = Math.round(centerY)
          const starOffsets: Array<[number, number]> = [
            [0, -3],
            [-1, -2],
            [1, -2],
            [-3, -1],
            [-2, -1],
            [-1, -1],
            [0, -1],
            [1, -1],
            [2, -1],
            [3, -1],
            [-2, 0],
            [-1, 0],
            [0, 0],
            [1, 0],
            [2, 0],
            [-1, 1],
            [0, 1],
            [1, 1],
            [-2, 2],
            [2, 2],
            [0, 2],
            [0, 3],
          ]

          ctx.fillStyle = 'rgba(12, 24, 16, 0.45)'
          ctx.fillRect(cx - px * 2, cy + px * 2, px * 4, px)
          ctx.fillStyle = '#fff7c0'
          for (const [dx, dy] of starOffsets) {
            ctx.fillRect(cx + dx * px - Math.floor(px / 2), cy + dy * px - Math.floor(px / 2), px, px)
          }
          ctx.fillStyle = '#f6c444'
          ctx.fillRect(cx - Math.floor(px / 2), cy - Math.floor(px / 2), px, px)
        } else {
          ctx.fillStyle = 'rgba(12, 24, 16, 0.45)'
          ctx.fillRect(spriteX + 1, spriteY + bodyHeight - 1, spriteSize - 2, 3)
          ctx.fillStyle = '#f8fafc'
          ctx.fillRect(spriteX - 1, spriteY - 1, spriteSize + 2, bodyHeight + 2)
          ctx.fillStyle = player.color
          ctx.fillRect(spriteX, spriteY, spriteSize, bodyHeight)
          ctx.fillStyle = 'rgba(255,255,255,0.22)'
          ctx.fillRect(spriteX + 1, spriteY + 1, spriteSize - 2, 2)
          ctx.fillStyle = 'rgba(0,0,0,0.25)'
          ctx.fillRect(spriteX + 1, spriteY + bodyHeight - 3, spriteSize - 2, 2)
        }

        if (player.isSelf) {
          ctx.strokeStyle = '#38bdf8'
          ctx.lineWidth = 2
          ctx.strokeRect(spriteX - 5, spriteY - 5, spriteSize + 10, bodyHeight + 10)
        }

        if (hoveredPlayerId === player.id) {
          ctx.strokeStyle = '#ffffff'
          ctx.lineWidth = 1.5
          ctx.strokeRect(spriteX - 5, spriteY - 5, spriteSize + 10, bodyHeight + 10)
        }

        if (selectedPlayerId === player.id) {
          ctx.strokeStyle = '#f59e0b'
          ctx.lineWidth = 2.5
          ctx.strokeRect(spriteX - 6, spriteY - 6, spriteSize + 12, bodyHeight + 12)
        }

        const label = player.isSelf ? 'You' : player.username
        ctx.font = '12px "Press Start 2P", "VT323", "Lucida Console", monospace'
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

      // tall grass foreground (drawn AFTER players)
      for (const grass of visibleTallGrass) {
        drawTallGrassForeground(timestamp, grass.tile, grass.screenX, grass.screenY, followPosition, selfMoving)
      }

      animationFrameRef.current = window.requestAnimationFrame(renderFrame)
    }

    animationFrameRef.current = window.requestAnimationFrame(renderFrame)
    return () => {
      window.cancelAnimationFrame(animationFrameRef.current)
      lastFrameTimeRef.current = null
    }
  }, [encounters, hoveredPlayerId, players, selectedPlayerId, terrain, viewportSize, world])

  const findNearestPlayer = (clientX: number, clientY: number): WorldPlayer | null => {
    const worldPoint = toWorldCoordinates(clientX, clientY)
    if (!worldPoint) return null

    const smoothedPlayers = players.map((player) => {
      const smoothed = smoothedPositionsRef.current.get(player.id)
      if (!smoothed) return player
      return { ...player, renderPosition: smoothed }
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

function encounterColorFromSpecies(species: string): string {
  let hash = 0
  for (let i = 0; i < species.length; i += 1) {
    hash = (hash * 31 + species.charCodeAt(i)) >>> 0
  }
  const hue = hash % 360
  return `hsl(${hue}, 64%, 58%)`
}
