import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { rarityClass, xpProgress } from './inventoryLogic.js'

describe('inventoryLogic', () => {
  it('maps term rarity to css class names', () => {
    assert.equal(rarityClass('COMMON'), 'term-rarity-common')
    assert.equal(rarityClass('RARE'), 'term-rarity-rare')
    assert.equal(rarityClass('LEGENDARY'), 'term-rarity-legendary')
  })

  it('computes xp progress labels and percent', () => {
    const progress = xpProgress(2, 30)
    assert.equal(progress.xpLabel, 'XP 30/300')
    assert.equal(progress.toNextLabel, 'XP to next: 20')
    assert.ok(progress.percent > 0 && progress.percent < 100)
  })

  it('caps max level terms at 100 percent', () => {
    const progress = xpProgress(5, 999)
    assert.equal(progress.percent, 100)
    assert.equal(progress.toNextLabel, 'XP to next: 0 (MAX)')
  })
})
