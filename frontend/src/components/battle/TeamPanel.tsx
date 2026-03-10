import type { BattleTermState } from '../../types/battle'

type TeamPanelProps = {
  terms: BattleTermState[]
  activeTermId: string
  disabled: boolean
  onSelectTerm: (termId: string) => void
}

export function TeamPanel({ terms, activeTermId, disabled, onSelectTerm }: TeamPanelProps) {
  return (
    <div className="battle-switch-grid">
      {terms.map((term) => (
        <button
          key={term.ownedTermId}
          type="button"
          disabled={disabled || term.fainted || term.hp <= 0 || term.ownedTermId === activeTermId}
          onClick={() => onSelectTerm(term.ownedTermId)}
        >
          <strong>Switch to {term.nickname || term.name}</strong>
          <span>Lv {term.level}</span>
          <span>
            HP {Math.round(term.hp)}/{term.maxHp}
          </span>
        </button>
      ))}
    </div>
  )
}
