import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { clampAudioVolume, toggleMuted, volumePercentToUnit } from './audioUiLogic.js'

describe('audioUiLogic', () => {
  it('clamps volume to [0, 1]', () => {
    assert.equal(clampAudioVolume(-2), 0)
    assert.equal(clampAudioVolume(0.45), 0.45)
    assert.equal(clampAudioVolume(5), 1)
  })

  it('converts slider percent to clamped unit volume', () => {
    assert.equal(volumePercentToUnit(0), 0)
    assert.equal(volumePercentToUnit(45), 0.45)
    assert.equal(volumePercentToUnit(150), 1)
  })

  it('toggles muted state', () => {
    assert.equal(toggleMuted(false), true)
    assert.equal(toggleMuted(true), false)
  })
})
