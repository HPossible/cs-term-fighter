import { useMemo, useState } from 'react'
import type { OwnedTermInventoryEntry } from '../../types/inventory'

const MAX_TERM_LEVEL = 5
const MAX_TERM_XP = 300

type InventoryPanelProps = {
  terms: OwnedTermInventoryEntry[]
  selectedTermIds: string[]
  selectionError: string | null
  onToggleTermSelection: (termId: string) => void
}

function rarityClass(rarity: OwnedTermInventoryEntry['rarity']): string {
  if (rarity === 'LEGENDARY') return 'term-rarity-legendary'
  if (rarity === 'RARE') return 'term-rarity-rare'
  return 'term-rarity-common'
}

function xpThresholdForLevel(level: number): number {
  if (level <= 1) return 0
  if (level === 2) return 10
  if (level === 3) return 50
  if (level === 4) return 140
  return MAX_TERM_XP
}

function xpToNextLevel(level: number): number {
  if (level >= MAX_TERM_LEVEL) return 0
  return 10 * level * level
}

function xpProgress(level: number, xp: number): { percent: number; label: string } {
  const normalizedLevel = Math.max(1, Math.min(level, MAX_TERM_LEVEL))
  const normalizedXP = Math.max(0, Math.min(xp, MAX_TERM_XP))
  if (normalizedLevel >= MAX_TERM_LEVEL) {
    return { percent: 100, label: `XP: ${normalizedXP}/${MAX_TERM_XP} (MAX)` }
  }

  const levelStartXP = xpThresholdForLevel(normalizedLevel)
  const needed = xpToNextLevel(normalizedLevel)
  const gained = Math.max(0, Math.min(normalizedXP - levelStartXP, needed))
  const percent = needed > 0 ? (gained / needed) * 100 : 100
  return { percent, label: `XP to next: ${gained}/${needed}` }
}

export function InventoryPanel({ terms, selectedTermIds, selectionError, onToggleTermSelection }: InventoryPanelProps) {
  const [hoveredTermId, setHoveredTermId] = useState<string | null>(null)

  const hoveredTerm = useMemo(
    () => terms.find((term) => term.id === hoveredTermId) ?? null,
    [hoveredTermId, terms],
  )
  const hoveredTermXP = useMemo(
    () => (hoveredTerm ? xpProgress(hoveredTerm.level, hoveredTerm.xp) : { percent: 0, label: '' }),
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
            <h3>{hoveredTerm.nickname ?? hoveredTerm.name}</h3>
            <span className={`term-rarity-chip ${rarityClass(hoveredTerm.rarity)}`}>{hoveredTerm.rarity}</span>
          </div>
          <p className="term-hover-meta">Key: {hoveredTerm.termKey}</p>
          <p className="term-hover-meta">Definition ID: {hoveredTerm.termDefinitionId}</p>
          <div className="term-stat-row">
            <span>Level {hoveredTerm.level}</span>
            <span>XP {hoveredTerm.xp}</span>
            <span>Power {hoveredTerm.power}</span>
            <span>HP {hoveredTerm.currentHp}/{hoveredTerm.maxHp}</span>
          </div>
          <div className="term-hp-bar">
            <div
              className="term-hp-fill"
              style={{ width: `${hoveredTermXP.percent}%` }}
            />
          </div>
          <p className="term-hover-meta">{hoveredTermXP.label}</p>
          <p className="term-hover-meta">Moves: {hoveredTerm.moves.join(', ')}</p>
        </div>
      ) : (
        <div className="term-hover-empty">Hover a term to see details.</div>
      )}
    </section>
  )
}
