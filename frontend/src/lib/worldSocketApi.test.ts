import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { decodeWorldSocketEventForTest } from './worldSocketApi.js'

describe('worldSocketApi invite decoding', () => {
  it('decodes battle_invite_received payload', () => {
    const decoded = decodeWorldSocketEventForTest({
      type: 'battle_invite_received',
      inviteId: 'invite-1',
      fromPlayerId: '11111111-1111-1111-1111-111111111111',
      expiresAt: '2026-01-01T00:00:20Z',
    })

    assert.deepEqual(decoded, {
      type: 'battle_invite_received',
      inviteId: 'invite-1',
      fromPlayerId: '11111111-1111-1111-1111-111111111111',
      expiresAt: '2026-01-01T00:00:20Z',
    })
  })

  it('decodes battle_invite_accepted payload', () => {
    const decoded = decodeWorldSocketEventForTest({
      type: 'battle_invite_accepted',
      inviteId: 'invite-9',
      battleId: 'battle-abc',
      playerAId: '11111111-1111-1111-1111-111111111111',
      playerBId: '22222222-2222-2222-2222-222222222222',
    })

    assert.deepEqual(decoded, {
      type: 'battle_invite_accepted',
      inviteId: 'invite-9',
      battleId: 'battle-abc',
      playerAId: '11111111-1111-1111-1111-111111111111',
      playerBId: '22222222-2222-2222-2222-222222222222',
    })
  })

  it('decodes battle_invite_failed payload with reason fallback', () => {
    const decoded = decodeWorldSocketEventForTest({
      type: 'battle_invite_failed',
      inviteId: 'invite-11',
      error: 'something went wrong',
    })

    assert.deepEqual(decoded, {
      type: 'battle_invite_failed',
      inviteId: 'invite-11',
      reason: 'something went wrong',
    })
  })

  it('decodes encounter level from connected payload', () => {
    const decoded = decodeWorldSocketEventForTest({
      type: 'connected',
      worldId: 'world-1',
      pokemons: [{ id: 'wild-1', species: 'python', level: 4, tile: { X: 3, Y: 7 } }],
    })

    assert.deepEqual(decoded, {
      type: 'connected',
      worldId: 'world-1',
      map: undefined,
      pokemons: [{ id: 'wild-1', species: 'python', level: 4, tile: { x: 3, y: 7 } }],
    })
  })
})
