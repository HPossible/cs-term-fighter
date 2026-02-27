import type { WorldPlayer } from '../../types/world'

type PlayerInfoPanelProps = {
  selfPlayer: WorldPlayer
  inspectedPlayer: WorldPlayer | null
  proximityTarget: WorldPlayer | null
  isCreatingBattle: boolean
  onInviteToBattle: () => void
}

export function PlayerInfoPanel({
  selfPlayer,
  inspectedPlayer,
  proximityTarget,
  isCreatingBattle,
  onInviteToBattle,
}: PlayerInfoPanelProps) {
  return (
    <aside className="player-panel">
      <h2>Your Player</h2>
      <div className="player-chip">
        <span className="player-dot" style={{ backgroundColor: selfPlayer.color }} />
        <strong>{selfPlayer.username}</strong>
      </div>
      <p>
        <span className="player-panel-label">Player ID:</span> {selfPlayer.id}
      </p>
      <p>
        <span className="player-panel-label">ELO:</span> {selfPlayer.elo}
      </p>
      <p>
        <span className="player-panel-label">Position:</span> ({selfPlayer.position.x}, {selfPlayer.position.y})
      </p>
      <p>
        <span className="player-panel-label">Avatar:</span> {selfPlayer.avatarUrl ?? 'placeholder'}
      </p>

      <h2 className="player-section-title">Battle Trigger</h2>
      {proximityTarget ? (
        <>
          <p>
            In range of <strong>{proximityTarget.username}</strong>
          </p>
          <button
            className="player-battle-button"
            type="button"
            disabled={isCreatingBattle}
            onClick={onInviteToBattle}
          >
            {isCreatingBattle ? 'Starting battle...' : 'Invite To Battle'}
          </button>
        </>
      ) : (
        <p className="player-panel-muted">No nearby opponent in battle range.</p>
      )}

      <h2 className="player-section-title">Inspected Player</h2>
      {inspectedPlayer ? (
        <>
          <div className="player-chip">
            <span className="player-dot" style={{ backgroundColor: inspectedPlayer.color }} />
            <strong>{inspectedPlayer.username}</strong>
          </div>
          <p>
            <span className="player-panel-label">Player ID:</span> {inspectedPlayer.id}
          </p>
          <p>
            <span className="player-panel-label">ELO:</span> {inspectedPlayer.elo}
          </p>
          <p>
            <span className="player-panel-label">Position:</span> ({inspectedPlayer.position.x},{' '}
            {inspectedPlayer.position.y})
          </p>
          <p>
            <span className="player-panel-label">Avatar:</span> {inspectedPlayer.avatarUrl ?? 'placeholder'}
          </p>
        </>
      ) : (
        <p className="player-panel-muted">Click any other player on the map to inspect them.</p>
      )}
    </aside>
  )
}
