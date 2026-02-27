import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { getBattleWsUrl } from './battleApi.js'

describe('battleApi', () => {
  it('builds websocket URL for battle stream', () => {
    const url = getBattleWsUrl('battle-123', 'user-abc')
    const parsed = new URL(url)

    assert.equal(parsed.pathname, '/ws/battles/battle-123')
    assert.equal(parsed.searchParams.get('userId'), 'user-abc')
    assert.ok(parsed.protocol === 'ws:' || parsed.protocol === 'wss:')
  })
})
