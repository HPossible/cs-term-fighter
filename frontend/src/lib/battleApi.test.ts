import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { getBattleWsUrl, getInventory } from './battleApi.js'

describe('battleApi', () => {
  it('builds websocket URL for battle stream', () => {
    const url = getBattleWsUrl('battle-123')
    const parsed = new URL(url)

    assert.equal(parsed.pathname, '/ws/battles/battle-123')
    assert.equal(parsed.search, '')
    assert.ok(parsed.protocol === 'ws:' || parsed.protocol === 'wss:')
  })

  it('maps inventory payload into inventory entries', async () => {
    const originalFetch = globalThis.fetch

    globalThis.fetch = (async () =>
      ({
        ok: true,
        json: async () => ({
          terms: [
            {
              ownedTermId: 'owned-1',
              name: 'Python',
              termKey: 'python',
              rarity: 'COMMON',
              level: 4,
              xp: 0,
              hp: 112,
              maxHp: 112,
              power: 45,
              moves: [{ name: 'Indent Strike' }, { name: 'Lambda Burst' }],
            },
          ],
        }),
      }) as Response) as typeof fetch

    try {
      const inventory = await getInventory()

      assert.equal(inventory.length, 1)
      assert.equal(inventory[0]?.id, 'owned-1')
      assert.equal(inventory[0]?.termKey, 'python')
      assert.equal(inventory[0]?.name, 'Python')
      assert.equal(inventory[0]?.currentHp, 112)
      assert.equal(inventory[0]?.maxHp, 112)
      assert.deepEqual(inventory[0]?.moves, ['Indent Strike', 'Lambda Burst'])
      assert.equal(typeof inventory[0]?.iconPath, 'string')
    } finally {
      globalThis.fetch = originalFetch
    }
  })
})