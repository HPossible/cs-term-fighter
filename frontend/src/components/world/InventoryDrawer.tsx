import { useMemo, useState } from 'react'
import type { OwnedTermInventoryEntry } from '../../types/inventory'

type InventoryPanelProps = {
  terms: OwnedTermInventoryEntry[]
}

function rarityClass(rarity: OwnedTermInventoryEntry['rarity']): string {
  if (rarity === 'LEGENDARY') return 'term-rarity-legendary'
  if (rarity === 'RARE') return 'term-rarity-rare'
  return 'term-rarity-common'
}

export function InventoryPanel({ terms }: InventoryPanelProps) {
  const [hoveredTermId, setHoveredTermId] = useState<string | null>(null)

  const hoveredTerm = useMemo(
    () => terms.find((term) => term.id === hoveredTermId) ?? null,
    [hoveredTermId, terms],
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
            className={`term-icon-cell ${rarityClass(term.rarity)}`}
            onMouseEnter={() => setHoveredTermId(term.id)}
            onMouseLeave={() => setHoveredTermId((current) => (current === term.id ? null : current))}
          >
            <img className="term-icon-image" src={term.iconPath} alt={term.name} />
            <span className="term-icon-level">Lv {term.level}</span>
          </div>
        ))}
      </div>

      {hoveredTerm ? (
        <div className="term-hover-card">
          <div className="term-hover-title-row">
            <h3>{hoveredTerm.nickname ?? hoveredTerm.name}</h3>
            <span className={`term-rarity-chip ${rarityClass(hoveredTerm.rarity)}`}>{hoveredTerm.rarity}</span>
          </div>
          <p className="term-hover-meta">Key: {hoveredTerm.termKey}</p>
          <p className="term-hover-meta">Definition ID: {hoveredTerm.termDefinitionId}</p>
          <div className="term-stat-row">
            <span>Level {hoveredTerm.level}</span>
            <span>XP {hoveredTerm.xp}</span>
            <span>Power {hoveredTerm.power}</span>
          </div>
          <div className="term-hp-bar">
            <div
              className="term-hp-fill"
              style={{ width: `${Math.max(0, Math.min((hoveredTerm.currentHp / hoveredTerm.maxHp) * 100, 100))}%` }}
            />
          </div>
          <p className="term-hover-meta">
            HP: {hoveredTerm.currentHp}/{hoveredTerm.maxHp}
          </p>
          <p className="term-hover-meta">Moves: {hoveredTerm.moves.join(', ')}</p>
        </div>
      ) : (
        <div className="term-hover-empty">Hover a term to see details.</div>
      )}
    </section>
  )
}
