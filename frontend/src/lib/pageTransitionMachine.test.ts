import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  beginCoveringTransition,
  beginUncoveringTransition,
  completeTransition,
  createIdleTransitionState,
  isMatchingCoveredTransition,
  markTransitionCovered,
  minCoverHoldRemainingMs,
} from './pageTransitionMachine.js'

describe('pageTransitionMachine', () => {
  it('moves idle -> covering -> covered_waiting -> uncovering -> idle for the same token', () => {
    const idle = createIdleTransitionState()
    const covering = beginCoveringTransition(idle, 'token-1', 'Preparing battle...')
    assert.ok(covering)
    assert.equal(covering.phase, 'covering')

    const covered = markTransitionCovered(covering, 'token-1', 1200)
    assert.ok(covered)
    assert.equal(covered.phase, 'covered_waiting')

    const uncovering = beginUncoveringTransition(covered, 'token-1')
    assert.ok(uncovering)
    assert.equal(uncovering.phase, 'uncovering')

    const done = completeTransition(uncovering, 'token-1')
    assert.ok(done)
    assert.equal(done.phase, 'idle')
    assert.equal(done.token, null)
  })

  it('rejects token mismatches and non-idle begin attempts', () => {
    const idle = createIdleTransitionState()
    const covering = beginCoveringTransition(idle, 'token-1', 'Preparing battle...')
    assert.ok(covering)

    assert.equal(beginCoveringTransition(covering, 'token-2', 'x'), null)
    assert.equal(markTransitionCovered(covering, 'token-2', 2000), null)

    const covered = markTransitionCovered(covering, 'token-1', 2000)
    assert.ok(covered)
    assert.equal(beginUncoveringTransition(covered, 'token-2'), null)
  })

  it('computes hold remaining from covered timestamp', () => {
    const idle = createIdleTransitionState()
    const covering = beginCoveringTransition(idle, 'token-1', 'Preparing battle...')
    assert.ok(covering)
    const covered = markTransitionCovered(covering, 'token-1', 1000)
    assert.ok(covered)

    assert.equal(minCoverHoldRemainingMs(covered, 1300, 700), 400)
    assert.equal(minCoverHoldRemainingMs(covered, 1700, 700), 0)
    assert.equal(isMatchingCoveredTransition(covered, 'token-1'), true)
    assert.equal(isMatchingCoveredTransition(covered, 'token-2'), false)
  })
})
