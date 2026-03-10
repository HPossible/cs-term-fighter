import { useEffect, useState } from 'react'
import type { BattleMove } from '../../types/battle'
import { describeBattleMove, toggleMoveHelp } from '../../lib/battleMoveInfo'

type BattleMoveGridProps = {
  moves: BattleMove[]
  disabled: boolean
  onSelectMove: (moveId: string) => void
  onBack: () => void
}

export function BattleMoveGrid({ moves, disabled, onSelectMove, onBack }: BattleMoveGridProps) {
  const [openHelpMoveId, setOpenHelpMoveId] = useState<string | null>(null)

  useEffect(() => {
    if (!openHelpMoveId) {
      return
    }
    if (!moves.some((move) => move.moveId === openHelpMoveId)) {
      setOpenHelpMoveId(null)
    }
  }, [moves, openHelpMoveId])

  return (
    <section className="battle-subpanel">
      <header className="battle-panel-header">
        <h3>Fight</h3>
      </header>

      <div className="battle-move-grid">
        {moves.map((move) => (
          <div key={move.moveId} className="battle-move-card">
            <button
              type="button"
              className="battle-subpanel-button battle-move-action"
              disabled={disabled || move.remaining <= 0}
              onClick={() => {
                setOpenHelpMoveId(null)
                onSelectMove(move.moveId)
              }}
            >
              <strong>{move.name}</strong>
              <span>PP {move.remaining}</span>
              <span>Power {move.power}</span>
              <span>Acc {move.accuracy}%</span>
            </button>
            <button
              type="button"
              className="battle-move-help"
              aria-label={`About ${move.name}`}
              onClick={(event) => {
                event.preventDefault()
                event.stopPropagation()
                setOpenHelpMoveId((current) => toggleMoveHelp(current, move.moveId))
              }}
            >
              ?
            </button>
            {openHelpMoveId === move.moveId ? (
              <div className="battle-move-help-popover" role="note" aria-label={`${move.name} details`}>
                {describeBattleMove(move).map((line) => (
                  <p key={line}>{line}</p>
                ))}
              </div>
            ) : null}
          </div>
        ))}
      </div>

      <button
        type="button"
        className="battle-back-button"
        onClick={() => {
          setOpenHelpMoveId(null)
          onBack()
        }}
      >
        Back
      </button>
    </section>
  )
}
