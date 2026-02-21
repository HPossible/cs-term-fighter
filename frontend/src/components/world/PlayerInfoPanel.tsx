import type { WorldPlayer } from '../../types/world'

type PlayerInfoPanelProps = {
  player: WorldPlayer | null
}

export function PlayerInfoPanel({ player }: PlayerInfoPanelProps) {
  if (!player) {
    return (
      <aside className="player-panel">
        <h2>Player Info</h2>
        <p className="player-panel-muted">Click a player on the map to inspect them.</p>
      </aside>
    )
  }

  return (
    <aside className="player-panel">
      <h2>Player Info</h2>
      <div className="player-chip">
        <span className="player-dot" style={{ backgroundColor: player.color }} />
        <strong>{player.username}</strong>
      </div>
      <p>
        <span className="player-panel-label">Player ID:</span> {player.id}
      </p>
      <p>
        <span className="player-panel-label">ELO:</span> {player.elo}
      </p>
      <p>
        <span className="player-panel-label">Position:</span> ({player.position.x}, {player.position.y})
      </p>
      <p>
        <span className="player-panel-label">Avatar:</span> {player.avatarUrl ?? 'placeholder'}
      </p>
    </aside>
  )
}
