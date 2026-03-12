import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { BattleTermState } from '../types/battle.js'
import { resolveBattleStatusCues } from './battleStatusCues.js'

function makeTerm(overrides: Partial<BattleTermState>): BattleTermState {
  return {
    ownedTermId: 't-1',
    name: 'React',
    termKey: 'react',
    level: 1,
    xp: 0,
    hp: 80,
    maxHp: 80,
    power: 20,
    fainted: false,
    moves: [],
    ...overrides,
  }
}

describe('battleStatusCues', () => {
  it('shows react repeat cast cue after util2', () => {
    const cues = resolveBattleStatusCues(makeTerm({
      termKey: 'react',
      volatile: { lastSuccessfulMoveSlot: 2 },
    }))
    assert.equal(cues.some((cue) => cue.tooltip === 'repeated cast extra damage'), true)
  })

  it('shows one poison cue per poison stack with next tick', () => {
    const cues = resolveBattleStatusCues(makeTerm({
      termKey: 'python',
      volatile: {
        poisons: [
          { sequence: [10, 10, 10], index: 1 },
          { sequence: [9, 18, 36], index: 0 },
        ],
      },
    }))

    const poisonCues = cues.filter((cue) => cue.id.startsWith('poison-'))
    assert.equal(poisonCues.length, 2)
    assert.equal(poisonCues[0].tooltip, 'poison damage: 10')
    assert.equal(poisonCues[1].tooltip, 'poison damage: 9')
  })

  it('shows cpp combo readiness from util4 -> util2 and util2 -> util1', () => {
    const moves = [
      { moveId: 'cpp-u1', name: 'u1', power: 0, accuracy: 100, remaining: 3, effects: [{ type: 'BONUS_IF_PREV_SLOT', requiredPrevSlot: 2, bonusDamage: 44 }] },
      { moveId: 'cpp-u2', name: 'u2', power: 0, accuracy: 100, remaining: 4, effects: [{ type: 'BONUS_IF_PREV_SLOT', requiredPrevSlot: 4, bonusDamage: 55 }] },
    ]

    const cuesAfter4 = resolveBattleStatusCues(makeTerm({
      termKey: 'cpp',
      moves,
      volatile: { lastSuccessfulMoveSlot: 4 },
    }))
    assert.equal(cuesAfter4.some((cue) => cue.tooltip.includes('util2')), true)

    const cuesAfter2 = resolveBattleStatusCues(makeTerm({
      termKey: 'cpp',
      moves,
      volatile: { lastSuccessfulMoveSlot: 2 },
    }))
    assert.equal(cuesAfter2.some((cue) => cue.tooltip.includes('util1')), true)
  })

  it('shows java and claude volatile cues', () => {
    const javaCues = resolveBattleStatusCues(makeTerm({
      termKey: 'java',
      volatile: { nextDamageMultiplier: 2 },
    }))
    assert.equal(javaCues.some((cue) => cue.tooltip === 'next damage double'), true)

    const claudeCues = resolveBattleStatusCues(makeTerm({
      termKey: 'claude',
      volatile: { routineStacks: 3 },
    }))
    assert.equal(claudeCues.some((cue) => cue.label === '3 stacks'), true)
  })
})
