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
import { enqueueBattlePresentation, releaseReadyBattlePresentations } from './battlePresentationQueue.js'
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

function withVersion(base: BattleState, version: number): BattleState {
  return {
    ...base,
    version,
    updatedAt: `2026-01-01T00:00:0${version}Z`,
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
    assert.equal(delta.actionNotificationId, delta.notifications[0].id)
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
    assert.equal(result.remainingSuppressedSelfSwitchTermNames.length, 0)
    assert.equal(result.consumedSuppressedSelfActionCount, 1)
  })

  it('maps switch notifications for both sides and exposes action id for queue binding', () => {
    const battle = makeBattle([
      {
        type: 'TERM_SWITCHED',
        actorPlayerId: 'p1',
        message: 'You switched to Python',
        turn: 1,
        occurredAt: '2026-01-01T00:00:03Z',
      },
      {
        type: 'TERM_SWITCHED',
        actorPlayerId: 'p2',
        message: 'Rival switched to Rust',
        turn: 1,
        occurredAt: '2026-01-01T00:00:04Z',
      },
    ])

    const cursor = {
      battleId: battle.battleId,
      nextEventIndex: 0,
      joinAnnounced: true,
    }

    const result = collectEventNotifications({
      battle,
      currentUserId: 'p1',
      cursor,
      suppressSelfSwitchTermNames: ['Python'],
    })

    assert.deepEqual(result.notifications.map((item) => item.text), ['Opponent switched to Rust!'])
    assert.equal(result.actionNotificationId, result.notifications[0].id)
    assert.equal(result.remainingSuppressedSelfSwitchTermNames.length, 0)
    assert.equal(result.consumedSuppressedSelfActionCount, 1)
  })

  it('avoids duplicate wild labels and shows move miss notifications', () => {
    const battle = makeBattle([
      {
        type: 'MOVE_USED',
        actorPlayerId: 'wild:enc-7',
        message: 'Python used Slash',
        turn: 1,
        occurredAt: '2026-01-01T00:00:03Z',
      },
      {
        type: 'MOVE_MISSED',
        actorPlayerId: 'wild:enc-7',
        message: 'Slash missed!',
        turn: 1,
        occurredAt: '2026-01-01T00:00:04Z',
      },
    ])
    battle.playerB.playerId = 'wild:enc-7'
    battle.playerB.username = 'Wild Python'

    const result = collectEventNotifications({
      battle,
      currentUserId: 'p1',
      cursor: {
        battleId: battle.battleId,
        nextEventIndex: 0,
        joinAnnounced: true,
      },
    })

    assert.deepEqual(result.notifications.map((item) => item.text), ['Wild Python used Slash!', 'Slash missed!'])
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

  it('releases queued snapshots in per-action order for pvp bursts', () => {
    const base = makeBattle([])
    const v2 = withVersion(base, 2)
    const v3 = withVersion(base, 3)

    const queued = enqueueBattlePresentation(
      enqueueBattlePresentation([], {
        battle: v2,
        releaseOnNotificationId: 'local-move:battle-1:1',
      }),
      {
        battle: v3,
        releaseOnNotificationId: 'enemy-move:battle-1:2',
      },
    )

    const pre = releaseReadyBattlePresentations({ queue: queued })
    assert.equal(pre.released.length, 0)

    const afterLocal = releaseReadyBattlePresentations({
      queue: pre.queue,
      completedNotificationId: 'local-move:battle-1:1',
    })
    assert.equal(afterLocal.released.length, 1)
    assert.equal(afterLocal.released[0].version, 2)

    const afterEnemy = releaseReadyBattlePresentations({
      queue: afterLocal.queue,
      completedNotificationId: 'enemy-move:battle-1:2',
    })
    assert.equal(afterEnemy.released.length, 1)
    assert.equal(afterEnemy.released[0].version, 3)
  })

  it('releases local then wild snapshots in sequence for wild battles', () => {
    const base = makeBattle([])
    const localAction = withVersion(base, 4)
    const wildCounter = withVersion(base, 5)

    const queued = enqueueBattlePresentation(
      enqueueBattlePresentation([], {
        battle: localAction,
        releaseOnNotificationId: 'local-move:battle-1:9',
      }),
      {
        battle: wildCounter,
        releaseOnNotificationId: 'enemy-move:battle-1:10',
      },
    )

    const afterLocal = releaseReadyBattlePresentations({
      queue: queued,
      completedNotificationId: 'local-move:battle-1:9',
    })
    assert.deepEqual(
      afterLocal.released.map((item) => item.version),
      [4],
    )

    const afterWild = releaseReadyBattlePresentations({
      queue: afterLocal.queue,
      completedNotificationId: 'enemy-move:battle-1:10',
    })
    assert.deepEqual(
      afterWild.released.map((item) => item.version),
      [5],
    )
  })
})
