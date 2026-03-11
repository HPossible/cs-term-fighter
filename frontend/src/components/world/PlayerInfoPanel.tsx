import { useEffect, useRef } from 'react'
import { termDescription } from '../../lib/termDescription'
import type { GridPosition, TerrainTile, WorldConfig, WorldEncounter, WorldPlayer } from '../../types/world'

type PlayerInfoPanelProps = {
  selfPlayer: WorldPlayer
  nearbyPlayers: WorldPlayer[]
  nearbyEncounters: WorldEncounter[]
  isCreatingBattle: boolean
  isCreatingWildBattle: boolean
  onInviteToBattle: (targetPlayerId: string) => void
  onStartWildBattle: (encounterId: string) => void
  world: WorldConfig
  terrain: TerrainTile[]
}

function MiniMap({
  world,
  terrain,
  selfPosition,
}: {
  world: WorldConfig
  terrain: TerrainTile[]
  selfPosition: GridPosition
}) {
  const canvasRef = useRef<HTMLCanvasElement>(null)

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) {
      return
    }
    const ctx = canvas.getContext('2d')
    if (!ctx) {
      return
    }

    canvas.width = world.width
    canvas.height = world.height
    ctx.imageSmoothingEnabled = false

    for (const tile of terrain) {
      let color = '#4d8f3f'
      if (tile.type === 'path') color = '#b68c59'
      if (tile.type === 'tall_grass') color = '#3e7e35'
      if (tile.type === 'tree') color = '#2f6d32'
      if (tile.type === 'flower') color = '#5ea84a'
      if (tile.type === 'rock') color = '#7e8b8f'
      if (tile.type === 'water') color = '#2f7ebf'
      if (tile.type === 'bridge') color = '#9a6b37'
      ctx.fillStyle = color
      ctx.fillRect(tile.x, tile.y, 1, 1)
    }

    const sx = Math.floor(selfPosition.x)
    const sy = Math.floor(selfPosition.y)
    const px = 2
    const starOffsets: Array<[number, number]> = [
      [0, -3], [-1, -2], [1, -2], [-2, -1], [-1, -1], [0, -1], [1, -1], [2, -1],
      [-1, 0], [0, 0], [1, 0], [-2, 1], [2, 1], [0, 2], [0, 3],
    ]
    ctx.fillStyle = '#1f1208'
    for (const [dx, dy] of starOffsets) {
      ctx.fillRect(sx + dx * px - 1, sy + dy * px - 1, px + 1, px + 1)
    }
    ctx.fillStyle = '#ffe06a'
    for (const [dx, dy] of starOffsets) {
      ctx.fillRect(sx + dx * px, sy + dy * px, px, px)
    }
    ctx.fillStyle = '#f7a615'
    ctx.fillRect(sx - 1, sy - 1, 3, 3)
  }, [selfPosition, terrain, world])

  return <canvas ref={canvasRef} className="player-minimap-canvas" aria-label="world minimap" />
}

export function PlayerInfoPanel({
  selfPlayer,
  nearbyPlayers,
  nearbyEncounters,
  isCreatingBattle,
  isCreatingWildBattle,
  onInviteToBattle,
  onStartWildBattle,
  world,
  terrain,
}: PlayerInfoPanelProps) {
  return (
    <aside className="player-panel">
      <div className="player-self-block">
        <p>
          <span className="player-panel-label">Position:</span> ({selfPlayer.position.x}, {selfPlayer.position.y})
        </p>
        <div className="player-minimap-shell">
          <div className="player-minimap-title">World Mini Map</div>
          <MiniMap world={world} terrain={terrain} selfPosition={selfPlayer.position} />
        </div>
      </div>

      <h2 className="player-section-title">Battle Trigger</h2>
      {nearbyPlayers.length > 0 ? (
        nearbyPlayers.map((player) => (
          <div key={`player-${player.id}`}>
            <p>
              Nearby player: <strong>{player.username}</strong>
            </p>
            <button
              className="player-battle-button player-battle-button-wide"
              type="button"
              disabled={isCreatingBattle}
              onClick={() => onInviteToBattle(player.id)}
            >
              {isCreatingBattle ? 'Starting battle...' : 'Start Battle'}
            </button>
          </div>
        ))
      ) : (
        <p className="player-panel-muted">No nearby players in battle range.</p>
      )}

      {nearbyEncounters.length > 0 ? (
        <>
          <p>
            Nearby wildterms:
          </p>
          {nearbyEncounters.map((encounter) => (
            <div key={`wild-${encounter.id}`}>
              <p>
                <strong>{encounter.species}</strong>{' '}
                <span className="player-nearby-description">- {termDescription(encounter.species)}</span> (Lv {encounter.level})
              </p>
              <button
                className="player-battle-button player-battle-button-wide"
                type="button"
                disabled={isCreatingWildBattle}
                onClick={() => onStartWildBattle(encounter.id)}
              >
                {isCreatingWildBattle ? 'Starting wild battle...' : 'Start Battle'}
              </button>
            </div>
          ))}
        </>
      ) : (
        <p className="player-panel-muted">No nearby wild encounters in battle range.</p>
      )}
    </aside>
  )
}
