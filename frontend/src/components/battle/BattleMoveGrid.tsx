import { useState } from 'react'
import type { BattleMove } from '../../types/battle'
import { describeBattleMove, moveInlineHint } from '../../lib/battleMoveInfo'

type BattleMoveGridProps = {
  moves: BattleMove[]
  disabled: boolean
  onSelectMove: (moveId: string) => void
  onBack: () => void
}

export function BattleMoveGrid({ moves, disabled, onSelectMove, onBack }: BattleMoveGridProps) {
  const [hoveredHelpMoveId, setHoveredHelpMoveId] = useState<string | null>(null)

  return (
    <section className="battle-subpanel">
      <header className="battle-panel-header">
        <h3>Fight</h3>
        <button
          type="button"
          className="battle-back-button battle-panel-header-back"
          onClick={onBack}
        >
          Back
        </button>
      </header>

      <div className="battle-move-grid">
        {moves.map((move, index) => {
          const slot = move.slot ?? index + 1
          const popoverClassName = slot % 2 === 1
            ? 'battle-move-help-popover battle-move-help-popover-right'
            : 'battle-move-help-popover battle-move-help-popover-left'
          return (
          <div key={move.moveId} className="battle-move-card">
            <button
              type="button"
              className="battle-subpanel-button battle-move-action"
              disabled={disabled || move.remaining <= 0}
              onClick={() => {
                onSelectMove(move.moveId)
              }}
            >
              <strong className="battle-move-name">{move.name}</strong>
              <span className="battle-move-row">PP {move.remaining} | Acc {move.accuracy}%</span>
              <span className="battle-move-row">Damage {move.power}</span>
              <span className="battle-move-hint">{moveInlineHint(move, moves) || '\u00A0'}</span>
            </button>
            <button
              type="button"
              className="battle-move-help"
              aria-label={`About ${move.name}`}
              onMouseEnter={() => setHoveredHelpMoveId(move.moveId)}
              onMouseLeave={() => setHoveredHelpMoveId((current) => (current === move.moveId ? null : current))}
              onFocus={() => setHoveredHelpMoveId(move.moveId)}
              onBlur={() => setHoveredHelpMoveId((current) => (current === move.moveId ? null : current))}
            >
              ?
            </button>
            {hoveredHelpMoveId === move.moveId ? (
              <div className={popoverClassName} role="tooltip" aria-label={`${move.name} details`}>
                {describeBattleMove(move, moves).map((line) => (
                  <p key={line}>{line}</p>
                ))}
              </div>
            ) : null}
          </div>
          )
        })}
      </div>
    </section>
  )
}
