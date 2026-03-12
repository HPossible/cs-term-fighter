import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { BattleMove } from '../types/battle.js'
import { describeBattleMove, moveInlineHint, toggleMoveHelp } from './battleMoveInfo.js'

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
  it('returns fallback description for moves without extra effects', () => {
    const lines = describeBattleMove(makeMove({ effects: [] }))
    assert.deepEqual(lines, ['No extra effects.'])
  })

  it('describes special move details and inline hints', () => {
    const move = makeMove({
      moveId: 'python-u2',
      name: 'Exponential Runtime',
      effects: [
        { type: 'POISON_SEQUENCE', sequence: [9, 18, 36], uniqueStatusKey: 'python-u2-poison' },
      ],
    })
    const lines = describeBattleMove(move)
    const hint = moveInlineHint(move, [move])
    assert.equal(lines.some((line) => line.includes('Growing poison over 3 turns')), true)
    assert.equal(lines.some((line) => line.includes('Unstackable')), true)
    assert.equal(hint.includes('growing poison'), true)
  })

  it('toggles one-open-at-a-time move help state', () => {
    assert.equal(toggleMoveHelp(null, 'a'), 'a')
    assert.equal(toggleMoveHelp('a', 'a'), null)
    assert.equal(toggleMoveHelp('a', 'b'), 'b')
  })
})
