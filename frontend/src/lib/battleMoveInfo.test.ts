import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { BattleMove } from '../types/battle.js'
import { describeBattleMove, toggleMoveHelp } from './battleMoveInfo.js'

function makeMove(overrides: Partial<BattleMove>): BattleMove {
  return {
    moveId: 'm1',
    name: 'Test Move',
    power: 30,
    accuracy: 95,
    remaining: 4,
    ...overrides,
  }
}

describe('battleMoveInfo', () => {
  it('returns fallback description for simple damaging move', () => {
    const lines = describeBattleMove(makeMove({ effects: [] }))
    assert.equal(lines[0].includes('Damage 30'), true)
    assert.equal(lines[1], 'Simple damaging utility')
  })

  it('describes typed effects', () => {
    const lines = describeBattleMove(makeMove({
      effects: [
        { type: 'HEAL_FIXED', amount: 24 },
        { type: 'POISON_SEQUENCE', sequence: [9, 18, 36] },
        { type: 'SET_NEXT_DAMAGE_MULTIPLIER', multiplier: 2 },
      ],
    }))
    assert.equal(lines.some((line) => line.includes('Heal 24')), true)
    assert.equal(lines.some((line) => line.includes('Poison ticks: 9 / 18 / 36')), true)
    assert.equal(lines.some((line) => line.includes('x2')), true)
  })

  it('toggles one-open-at-a-time move help state', () => {
    assert.equal(toggleMoveHelp(null, 'a'), 'a')
    assert.equal(toggleMoveHelp('a', 'a'), null)
    assert.equal(toggleMoveHelp('a', 'b'), 'b')
  })
})
