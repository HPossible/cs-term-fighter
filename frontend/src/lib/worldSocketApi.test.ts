import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { decodeWorldSocketEventForTest } from './worldSocketApi.js'

describe('worldSocketApi invite decoding', () => {
  it('decodes battle_invite_pending payload', () => {
    const decoded = decodeWorldSocketEventForTest({
      type: 'battle_invite_pending',
      inviteId: 'invite-2',
      toPlayerId: '22222222-2222-2222-2222-222222222222',
      expiresAt: '2026-01-01T00:00:20Z',
    })

    assert.deepEqual(decoded, {
      type: 'battle_invite_pending',
      inviteId: 'invite-2',
      toPlayerId: '22222222-2222-2222-2222-222222222222',
      expiresAt: '2026-01-01T00:00:20Z',
    })
  })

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

  it('decodes invite rejected and expired payloads', () => {
    const rejected = decodeWorldSocketEventForTest({
      type: 'battle_invite_rejected',
      inviteId: 'invite-4',
      byPlayerId: '33333333-3333-3333-3333-333333333333',
    })
    const expired = decodeWorldSocketEventForTest({
      type: 'battle_invite_expired',
      inviteId: 'invite-4',
    })

    assert.deepEqual(rejected, {
      type: 'battle_invite_rejected',
      inviteId: 'invite-4',
      byPlayerId: '33333333-3333-3333-3333-333333333333',
    })
    assert.deepEqual(expired, {
      type: 'battle_invite_expired',
      inviteId: 'invite-4',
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

  it('clamps encounter levels into [1, 4] with fallback default level 1', () => {
    const decoded = decodeWorldSocketEventForTest({
      type: 'connected',
      worldId: 'world-1',
      pokemons: [
        { id: 'wild-hi', species: 'python', level: 9, tile: { X: 0, Y: 1 } },
        { id: 'wild-lo', species: 'git', level: 0, tile: { X: 2, Y: 3 } },
        { id: 'wild-default', species: 'docker', tile: { X: 4, Y: 5 } },
      ],
    })

    assert.deepEqual(decoded, {
      type: 'connected',
      worldId: 'world-1',
      map: undefined,
      pokemons: [
        { id: 'wild-hi', species: 'python', level: 4, tile: { x: 0, y: 1 } },
        { id: 'wild-lo', species: 'git', level: 1, tile: { x: 2, y: 3 } },
        { id: 'wild-default', species: 'docker', level: 1, tile: { x: 4, y: 5 } },
      ],
    })
  })

  it('returns null for unknown message type', () => {
    const decoded = decodeWorldSocketEventForTest({
      type: 'unexpected_event',
      foo: 'bar',
    })

    assert.equal(decoded, null)
  })
})
