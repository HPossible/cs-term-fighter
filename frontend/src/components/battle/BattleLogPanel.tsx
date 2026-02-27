import type { BattleEvent } from '../../types/battle'

type BattleLogPanelProps = {
  events: BattleEvent[]
}

export function BattleLogPanel({ events }: BattleLogPanelProps) {
  return (
    <section className="battle-log">
      <h2>Battle Log</h2>
      <ul>
        {[...events].reverse().map((entry, index) => (
          <li key={`${entry.occurredAt}-${index}`}>
            <strong>{entry.type}</strong> - {entry.message}
          </li>
        ))}
      </ul>
    </section>
  )
}
