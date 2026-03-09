import type { BattleEvent } from '../../types/battle'

type BattleLogPanelProps = {
  events: BattleEvent[]
  open: boolean
  onToggle: () => void
}

export function BattleLogPanel({ events, open, onToggle }: BattleLogPanelProps) {
  return (
    <section className={`battle-log ${open ? '' : 'battle-log-collapsed'}`}>
      <header className="battle-panel-header">
        <h2>Battle Log</h2>
        <button type="button" className="battle-log-toggle" onClick={onToggle}>
          {open ? 'Collapse' : 'Expand'}
        </button>
      </header>
      {open ? (
        <ul>
          {[...events].reverse().map((entry, index) => (
            <li key={`${entry.occurredAt}-${index}`}>
              <strong>{entry.type}</strong> - {entry.message}
            </li>
          ))}
        </ul>
      ) : (
        <p className="battle-muted">Log hidden. Use Show Log to view events.</p>
      )}
    </section>
  )
}
