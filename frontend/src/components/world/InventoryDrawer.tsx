import { useMemo, useState } from 'react'
import { rarityClass, xpProgress } from '../../lib/inventoryLogic'
import { termDescription } from '../../lib/termDescription'
import type { OwnedTermInventoryEntry } from '../../types/inventory'

type InventoryPanelProps = {
  terms: OwnedTermInventoryEntry[]
  selectedTermIds: string[]
  selectionError: string | null
  onToggleTermSelection: (termId: string) => void
}

export function InventoryPanel({ terms, selectedTermIds, selectionError, onToggleTermSelection }: InventoryPanelProps) {
  const [hoveredTermId, setHoveredTermId] = useState<string | null>(null)

  const hoveredTerm = useMemo(
    () => terms.find((term) => term.id === hoveredTermId) ?? null,
    [hoveredTermId, terms],
  )
  const hoveredTermXP = useMemo(
    () => (hoveredTerm ? xpProgress(hoveredTerm.level, hoveredTerm.xp) : { percent: 0, xpLabel: '', toNextLabel: '' }),
    [hoveredTerm],
  )

  return (
    <section className="inventory-panel">
      <div className="inventory-header">
        <h2>Your Terms ({terms.length})</h2>
      </div>
      <p className="inventory-subtitle">Hover a term icon to inspect details.</p>

      <div className="inventory-grid">
        {terms.map((term) => (
          <div
            key={term.id}
            className={`term-icon-cell ${rarityClass(term.rarity)} ${selectedTermIds.includes(term.id) ? 'term-icon-cell-selected' : ''}`}
            role="button"
            tabIndex={0}
            onClick={() => onToggleTermSelection(term.id)}
            onKeyDown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault()
                onToggleTermSelection(term.id)
              }
            }}
            onMouseEnter={() => setHoveredTermId(term.id)}
            onMouseLeave={() => setHoveredTermId((current) => (current === term.id ? null : current))}
          >
            <img className="term-icon-image" src={term.iconPath} alt={term.name} />
            <span className="term-icon-level">Lv {term.level}</span>
          </div>
        ))}
      </div>
      {selectedTermIds.length > 0 ? (
        <p className="inventory-selection-line">
          Selected terms:{' '}
          {selectedTermIds
            .map((termID) => terms.find((term) => term.id === termID)?.nickname ?? terms.find((term) => term.id === termID)?.name ?? termID)
            .join(', ')}
        </p>
      ) : null}
      {selectionError ? <p className="inventory-selection-error">{selectionError}</p> : null}

      {hoveredTerm ? (
        <div className="term-hover-card">
          <div className="term-hover-title-row">
            <h3>{hoveredTerm.name}</h3>
            <span className={`term-rarity-chip ${rarityClass(hoveredTerm.rarity)}`}>{hoveredTerm.rarity}</span>
          </div>
          <p className="term-hover-meta">{termDescription(hoveredTerm.termKey || hoveredTerm.name)}</p>
          <div className="term-stat-row">
            <span>Level {hoveredTerm.level}</span>
            <span>{hoveredTermXP.xpLabel}</span>
            <span>HP {hoveredTerm.currentHp}/{hoveredTerm.maxHp}</span>
          </div>
          <div className="term-hp-bar">
            <div
              className="term-hp-fill"
              style={{ width: `${hoveredTermXP.percent}%` }}
            />
          </div>
          <p className="term-hover-meta">{hoveredTermXP.toNextLabel}</p>
          <p className="term-hover-meta">Moves: {hoveredTerm.moves.join(', ')}</p>
        </div>
      ) : (
        <div className="term-hover-empty">Hover a term to see details.</div>
      )}
    </section>
  )
}
