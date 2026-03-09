import type { BattleMove } from '../../types/battle'

type MovePanelProps = {
  moves: BattleMove[]
  disabled: boolean
  onSelectMove: (moveId: string) => void
}

export function MovePanel({ moves, disabled, onSelectMove }: MovePanelProps) {
  return (
    <div className="battle-move-grid">
      {moves.map((move) => (
        <button
          key={move.moveId}
          type="button"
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
  )
}
