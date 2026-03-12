import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { colorFromID, isBattleEligiblePlayerID, mapCharToTileType, shortNameFromID } from './worldPageLogic.js'

describe('worldPageLogic', () => {
  it('maps map chars to tile types', () => {
    assert.equal(mapCharToTileType('~', 0, 0), 'water')
    assert.equal(mapCharToTileType('.', 0, 0), 'path')
    assert.equal(mapCharToTileType('G', 0, 0), 'tall_grass')
    assert.equal(mapCharToTileType('H', 0, 0), 'bridge')
    assert.equal(mapCharToTileType('?', 0, 0), 'grass')
  })

  it('formats player IDs into short display names', () => {
    assert.equal(shortNameFromID(''), 'guest')
    assert.equal(shortNameFromID('short-id'), 'short-id')
    assert.equal(shortNameFromID('1234567890abcdef'), '12345678...')
  })

  it('validates battle eligibility IDs', () => {
    const validID = '123e4567-e89b-12d3-a456-426614174000'
    const otherID = '123e4567-e89b-12d3-a456-426614174001'

    assert.equal(isBattleEligiblePlayerID('bad', new Set()), false)
    assert.equal(isBattleEligiblePlayerID(validID, new Set()), true)
    assert.equal(isBattleEligiblePlayerID(validID, new Set([validID])), true)
    assert.equal(isBattleEligiblePlayerID(validID, new Set([otherID])), false)
  })

  it('returns stable deterministic colors by ID', () => {
    const a = colorFromID('player-a')
    const b = colorFromID('player-a')
    const c = colorFromID('player-b')

    assert.equal(a, b)
    assert.ok(a.startsWith('hsl('))
    assert.notEqual(a, c)
  })
})
