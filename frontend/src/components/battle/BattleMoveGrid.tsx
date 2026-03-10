import type { BattleMove } from '../../types/battle'

type BattleMoveGridProps = {
  moves: BattleMove[]
  disabled: boolean
  onSelectMove: (moveId: string) => void
  onBack: () => void
}

export function BattleMoveGrid({ moves, disabled, onSelectMove, onBack }: BattleMoveGridProps) {
  return (
    <section className="battle-subpanel">
      <header className="battle-panel-header">
        <h3>Fight</h3>
      </header>

      <div className="battle-move-grid">
        {moves.map((move) => (
          <button
            key={move.moveId}
            type="button"
            className="battle-subpanel-button"
            disabled={disabled || move.remaining <= 0}
            onClick={() => onSelectMove(move.moveId)}
          >
            <strong>{move.name}</strong>
            <span>PP {move.remaining}</span>
            <span>Power {move.power}</span>
            <span>Acc {move.accuracy}%</span>
          </button>
        ))}
      </div>

      <button type="button" className="battle-back-button" onClick={onBack}>
        Back
      </button>
    </section>
  )
}
