import type { BattleSideState, BattleTermState } from '../../types/battle'

type ActiveTermPanelProps = {
  label: string
  side: BattleSideState | null
  activeTerm: BattleTermState | null
  emptyMessage?: string
}

function hpPercent(term: BattleTermState): number {
  if (term.maxHp <= 0) {
    return 0
  }
  return Math.max(0, Math.min(100, Math.round((term.hp / term.maxHp) * 100)))
}

export function ActiveTermPanel({ label, side, activeTerm, emptyMessage }: ActiveTermPanelProps) {
  return (
    <article className="battle-side-card">
      <h2>{label}</h2>
      {side ? (
        <>
          <p>
            {side.username} (<code>{side.playerId}</code>)
          </p>
          <p>
            Elo: {side.currentElo} (start {side.startingElo})
          </p>
          {activeTerm ? (
            <div className="battle-active-term">
              <h3>{activeTerm.name}</h3>
              <p>
                HP: {activeTerm.hp}/{activeTerm.maxHp}
              </p>
              <div className="battle-hp-bar">
                <div style={{ width: `${hpPercent(activeTerm)}%` }} />
              </div>
              <p>Power: {activeTerm.power}</p>
            </div>
          ) : (
            <p className="battle-muted">No active term</p>
          )}
        </>
      ) : (
        <p className="battle-muted">{emptyMessage ?? 'No player data'}</p>
      )}
    </article>
  )
}
