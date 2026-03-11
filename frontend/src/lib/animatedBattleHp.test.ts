import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  buildAnimatedBattleState,
  clampHp,
  stepAnimatedHp,
  termAnimationKey,
} from './animatedBattleHp.js'
import type { BattleState } from '../types/battle.js'

const sampleBattle: BattleState = {
  battleId: 'battle-1',
  status: 'ONGOING',
  turn: 1,
  turnPlayerId: 'p1',
  playerA: {
    playerId: 'p1',
    username: 'A',
    startingElo: 1200,
    currentElo: 1200,
    activeTermIndex: 0,
    terms: [
      {
        ownedTermId: 'a-1',
        name: 'Python',
        level: 1,
        xp: 0,
        hp: 80,
        maxHp: 100,
        power: 35,
        fainted: false,
        moves: [],
      },
    ],
  },
  playerB: {
    playerId: 'p2',
    username: 'B',
    startingElo: 1200,
    currentElo: 1200,
    activeTermIndex: 0,
    terms: [
      {
        ownedTermId: 'b-1',
        name: 'Git',
        level: 1,
        xp: 0,
        hp: 66,
        maxHp: 90,
        power: 31,
        fainted: false,
        moves: [],
      },
    ],
  },
  events: [],
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  version: 1,
}

describe('animatedBattleHp', () => {
  it('clamps hp values into [0, maxHp]', () => {
    assert.equal(clampHp(-4, 100), 0)
    assert.equal(clampHp(58, 100), 58)
    assert.equal(clampHp(150, 100), 100)
  })

  it('steps downward over time and converges exactly', () => {
    const first = stepAnimatedHp(80, 20, 0.2)
    assert.ok(first < 80)
    assert.ok(first > 20)

    const final = stepAnimatedHp(20.001, 20, 0.1)
    assert.equal(final, 20)
  })

  it('handles rapid target changes without overshooting bounds', () => {
    const down = stepAnimatedHp(75, 40, 0.12)
    const retargeted = stepAnimatedHp(down, 18, 0.08)

    assert.ok(retargeted <= down)
    assert.ok(retargeted >= 18)
    assert.ok(retargeted >= 0)
  })

  it('uses linear per-second velocity for hp loss until target clamp', () => {
    const stepped = stepAnimatedHp(80, 20, 0.25)
    assert.equal(stepped, 62)

    const clamped = stepAnimatedHp(80, 79, 0.25)
    assert.equal(clamped, 79)
  })

  it('builds a cloned battle with animated hp overrides', () => {
    const aKey = termAnimationKey('p1', sampleBattle.playerA.terms[0], 0)
    const bKey = termAnimationKey('p2', sampleBattle.playerB.terms[0], 0)

    const display = buildAnimatedBattleState(sampleBattle, {
      [aKey]: 47.4,
      [bKey]: 0,
    })

    assert.ok(display)
    assert.notEqual(display, sampleBattle)
    assert.equal(display?.playerA.terms[0].hp, 47.4)
    assert.equal(display?.playerB.terms[0].hp, 0)
    assert.equal(sampleBattle.playerA.terms[0].hp, 80)
    assert.equal(sampleBattle.playerB.terms[0].hp, 66)
  })
})
