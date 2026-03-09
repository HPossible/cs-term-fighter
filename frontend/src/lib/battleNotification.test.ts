import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  buildNotificationSchedule,
  collectEventNotifications,
  createJoinNotification,
  createLocalMoveNotification,
  postTypingHoldMs,
  syncNotificationCursor,
  typingDurationMs,
  type BattleNotification,
} from './battleNotification.js'
import type { BattleState } from '../types/battle.js'

function makeBattle(events: BattleState['events']): BattleState {
  return {
    battleId: 'battle-1',
    status: 'ONGOING',
    turn: 1,
    turnPlayerId: 'p1',
    playerA: {
      playerId: 'p1',
      username: 'You',
      startingElo: 1000,
      currentElo: 1000,
      activeTermIndex: 0,
      terms: [],
    },
    playerB: {
      playerId: 'p2',
      username: 'Rival',
      startingElo: 1000,
      currentElo: 1000,
      activeTermIndex: 0,
      terms: [],
    },
    events,
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
    version: 1,
  }
}

describe('battleNotification', () => {
  it('tracks cursor baseline and only emits new events after baseline', () => {
    const initialBattle = makeBattle([
      { type: 'BATTLE_CREATED', message: 'Battle started', turn: 1, occurredAt: '2026-01-01T00:00:01Z' },
    ])

    let cursor = syncNotificationCursor(null, initialBattle)
    const join = createJoinNotification(cursor)
    assert.equal(join.notification?.text, 'You joined the battle!')
    cursor = join.cursor

    const baseline = collectEventNotifications({
      battle: initialBattle,
      currentUserId: 'p1',
      cursor,
    })
    assert.equal(baseline.notifications.length, 0)

    const nextBattle = makeBattle([
      ...initialBattle.events,
      {
        type: 'MOVE_USED',
        actorPlayerId: 'p2',
        message: 'RivalTerm used Shadow Pulse',
        turn: 1,
        occurredAt: '2026-01-01T00:00:03Z',
      },
    ])

    const delta = collectEventNotifications({
      battle: nextBattle,
      currentUserId: 'p1',
      cursor: baseline.cursor,
    })

    assert.equal(delta.notifications.length, 1)
    assert.equal(delta.notifications[0].text, 'Opponent used Shadow Pulse!')
  })

  it('maps faint and switch/result notifications and suppresses self move duplicates', () => {
    const battle = makeBattle([
      {
        type: 'MOVE_USED',
        actorPlayerId: 'p1',
        message: 'MyTerm used Flame Burst',
        turn: 1,
        occurredAt: '2026-01-01T00:00:03Z',
      },
      {
        type: 'TERM_FAINTED',
        actorPlayerId: 'p2',
        message: 'Docker fainted',
        turn: 1,
        occurredAt: '2026-01-01T00:00:04Z',
      },
      {
        type: 'SWITCH_REQUIRED',
        actorPlayerId: 'p2',
        message: 'Rival must switch terms',
        turn: 2,
        occurredAt: '2026-01-01T00:00:05Z',
      },
      {
        type: 'BATTLE_COMPLETED',
        actorPlayerId: 'p1',
        message: 'Battle complete',
        turn: 2,
        occurredAt: '2026-01-01T00:00:06Z',
      },
    ])
    battle.winnerPlayerId = 'p1'

    const cursor = {
      battleId: battle.battleId,
      nextEventIndex: 0,
      joinAnnounced: true,
    }

    const result = collectEventNotifications({
      battle,
      currentUserId: 'p1',
      cursor,
      suppressSelfMoveNames: ['Flame Burst'],
    })

    assert.deepEqual(
      result.notifications.map((item) => item.text),
      ['Docker has fainted!', 'Opponent must choose a replacement term.', 'You won the battle!'],
    )
    assert.equal(result.remainingSuppressedSelfMoveNames.length, 0)
  })

  it('clamps typing and hold durations', () => {
    assert.equal(typingDurationMs('x') >= 650, true)
    assert.equal(typingDurationMs('x'.repeat(300)) <= 3000, true)
    assert.equal(postTypingHoldMs('x', true) >= 900, true)
    assert.equal(postTypingHoldMs('x'.repeat(300), true) <= 2600, true)
    assert.equal(postTypingHoldMs('x', false), 320)
  })

  it('schedules queued notifications sequentially', () => {
    const items: BattleNotification[] = [
      createLocalMoveNotification('Slash', 'a'),
      {
        id: 'enemy:1',
        text: 'Opponent used Counter!',
        kind: 'enemy_move',
        blocking: true,
      },
    ]

    const schedule = buildNotificationSchedule(items)
    assert.equal(schedule.length, 2)
    assert.equal(schedule[1].startMs, schedule[0].endMs)
    assert.equal(schedule[0].typingDoneMs > schedule[0].startMs, true)
    assert.equal(schedule[1].endMs > schedule[1].typingDoneMs, true)
  })
})
