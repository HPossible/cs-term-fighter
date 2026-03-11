import type { BattleActionMode } from '../../types/battle'

type BattleCommandPanelProps = {
  mode: BattleActionMode
  busy: boolean
  isMyTurn: boolean
  needsSwitch: boolean
  isCompleted: boolean
  hasActiveTerm: boolean
  logOpen: boolean
  onOpenFight: () => void
  onOpenSwitch: () => void
  onForfeit: () => void
  onToggleLog: () => void
}

export function BattleCommandPanel({
  mode,
  busy,
  isMyTurn,
  needsSwitch,
  isCompleted,
  hasActiveTerm,
  logOpen,
  onOpenFight,
  onOpenSwitch,
  onForfeit,
  onToggleLog,
}: BattleCommandPanelProps) {
  const fightDisabled = busy || isCompleted || !isMyTurn || needsSwitch || !hasActiveTerm
  const switchDisabled = busy || isCompleted || !hasActiveTerm || (!needsSwitch && !isMyTurn)
  const forfeitDisabled = busy
  const switchLabel = isCompleted ? 'Action' : 'Switch'
  const forfeitLabel = isCompleted ? 'Return' : 'Forfeit'
  const fightClassName = `battle-command-button battle-command-fight${mode === 'FIGHT' ? ' battle-command-active' : ''}`
  const switchClassName = `battle-command-button battle-command-switch${mode === 'SWITCH' ? ' battle-command-active' : ''}`
  const forfeitClassName = 'battle-command-button battle-command-forfeit'
  const logClassName = `battle-command-button battle-command-log${logOpen ? ' battle-command-active' : ''}`

  return (
    <section className="battle-command-panel">
      <header className="battle-panel-header">
        <h2>Choose Action</h2>
        {needsSwitch ? (
          <p className="battle-warning">Your active term fainted. Select a replacement term.</p>
        ) : isCompleted ? (
          <p className="battle-muted">Battle completed.</p>
        ) : isMyTurn ? (
          <p className="battle-muted">Your turn.</p>
        ) : (
          <p className="battle-muted">Waiting for opponent action.</p>
        )}
      </header>

      <div className="battle-command-grid">
        <button type="button" className={fightClassName} disabled={fightDisabled} onClick={onOpenFight}>
          Fight
        </button>
        <button type="button" className={switchClassName} disabled={switchDisabled} onClick={onOpenSwitch}>
          {switchLabel}
        </button>
        <button type="button" className={forfeitClassName} disabled={forfeitDisabled} onClick={onForfeit}>
          {forfeitLabel}
        </button>
        <button type="button" className={logClassName} onClick={onToggleLog}>
          {logOpen ? 'Hide Log' : 'Show Log'}
        </button>
      </div>
    </section>
  )
}
