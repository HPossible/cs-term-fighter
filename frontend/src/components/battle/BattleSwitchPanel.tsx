import type { BattleTermState } from '../../types/battle'

type BattleSwitchPanelProps = {
  terms: BattleTermState[]
  activeTermId: string
  disabled: boolean
  disabledTermIDs?: ReadonlySet<string>
  forceMode: boolean
  onSelectTerm: (termId: string) => void
  onBack: () => void
}

export function BattleSwitchPanel({
  terms,
  activeTermId,
  disabled,
  disabledTermIDs,
  forceMode,
  onSelectTerm,
  onBack,
}: BattleSwitchPanelProps) {
  return (
    <section className="battle-subpanel">
      <header className="battle-panel-header">
        <h3>Switch Term</h3>
      </header>

      <div className="battle-switch-grid">
        {terms.map((term) => (
          <button
            key={term.ownedTermId}
            type="button"
            className="battle-subpanel-button"
            disabled={
              disabled ||
              term.fainted ||
              term.hp <= 0 ||
              term.ownedTermId === activeTermId ||
              Boolean(disabledTermIDs?.has(term.ownedTermId))
            }
            onClick={() => onSelectTerm(term.ownedTermId)}
          >
            <strong>{term.nickname || term.name}</strong>
            <span>Lv {term.level}</span>
            <span>
              HP {Math.round(term.hp)}/{term.maxHp}
            </span>
            <span>Power {term.power}</span>
          </button>
        ))}
      </div>

      {!forceMode ? (
        <button type="button" className="battle-back-button" onClick={onBack}>
          Back
        </button>
      ) : null}
    </section>
  )
}
