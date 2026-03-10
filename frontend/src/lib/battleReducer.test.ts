import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { battleReducer, initialBattleViewState, resolveBattleSides } from './battleReducer.js'
import type { BattleState } from '../types/battle.js'

const sampleBattle: BattleState = {
  battleId: 'b1',
  status: 'ONGOING',
  turn: 1,
  turnPlayerId: 'p1',
  playerA: {
    playerId: 'p1',
    username: 'A',
    startingElo: 1200,
    currentElo: 1200,
    activeTermIndex: 0,
    terms: [],
  },
  playerB: {
    playerId: 'p2',
    username: 'B',
    startingElo: 1200,
    currentElo: 1200,
    activeTermIndex: 0,
    terms: [],
  },
  events: [],
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  version: 1,
}

describe('battleReducer', () => {
  it('sets snapshot and clears previous errors', () => {
    const withError = battleReducer(initialBattleViewState, { type: 'ERROR_SET', message: 'boom' })
    const next = battleReducer(withError, { type: 'SNAPSHOT_RECEIVED', battle: sampleBattle })

    assert.equal(next.error, null)
    assert.equal(next.battle?.battleId, 'b1')
  })

  it('ignores stale snapshot versions for the same battle', () => {
    const v2 = battleReducer(initialBattleViewState, {
      type: 'SNAPSHOT_RECEIVED',
      battle: { ...sampleBattle, version: 2 },
    })
    const stale = battleReducer(v2, {
      type: 'SNAPSHOT_RECEIVED',
      battle: { ...sampleBattle, version: 1 },
    })

    assert.equal(stale.battle?.version, 2)
  })

  it('resolves sides from perspective user id', () => {
    const fromA = resolveBattleSides(sampleBattle, 'p1')
    assert.equal(fromA.me?.playerId, 'p1')
    assert.equal(fromA.opponent?.playerId, 'p2')

    const unknown = resolveBattleSides(sampleBattle, 'p3')
    assert.equal(unknown.me, null)
    assert.equal(unknown.opponent, null)
  })
})
