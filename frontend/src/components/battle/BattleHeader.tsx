import type { BattleState } from '../../types/battle'

type ConnectionState = 'connecting' | 'connected' | 'disconnected'

type BattleHeaderProps = {
  battleId: string
  battle: BattleState | null
  connectionState: ConnectionState
}

export function BattleHeader({ battleId, battle, connectionState }: BattleHeaderProps) {
  return (
    <header className="battle-header-row">
      <div>
        <h1>Battle Scene</h1>
        <p className="battle-muted">
          Battle ID: <code>{battleId}</code>
        </p>
        {battle ? (
          <p className="battle-muted">
            Turn <strong>{battle.turn}</strong> | Current Player: <code>{battle.turnPlayerId}</code>
          </p>
        ) : null}
      </div>
      <div className={`battle-connection battle-${connectionState}`}>{connectionState.toUpperCase()}</div>
    </header>
  )
}
