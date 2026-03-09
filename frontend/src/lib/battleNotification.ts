import type { BattleEvent, BattleState } from '../types/battle.js'

export type BattleNotificationKind =
  | 'join'
  | 'local_move'
  | 'enemy_move'
  | 'faint'
  | 'switch_required'
  | 'battle_result'

export type BattleNotification = {
  id: string
  text: string
  kind: BattleNotificationKind
  blocking: boolean
  sourceEventKey?: string
}

export type BattleNotificationCursor = {
  battleId: string
  nextEventIndex: number
  joinAnnounced: boolean
}

export type NotificationScheduleWindow = {
  id: string
  startMs: number
  typingDoneMs: number
  endMs: number
  blocking: boolean
}

const MIN_TYPING_MS = 650
const MAX_TYPING_MS = 3000
const TYPING_MS_PER_CHAR = 34
const MIN_BLOCK_HOLD_MS = 900
const MAX_BLOCK_HOLD_MS = 2600
const BLOCK_HOLD_MS_PER_CHAR = 24
const NON_BLOCK_HOLD_MS = 320

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

function isWildPlayer(playerId: string): boolean {
  return playerId.startsWith('wild:')
}

function eventKey(battleId: string, event: BattleEvent, index: number): string {
  return `${battleId}:${index}:${event.occurredAt}:${event.type}:${event.actorPlayerId ?? ''}`
}

function messageMoveName(message: string): string {
  const match = / used (.+)$/i.exec(message.trim())
  return (match?.[1] ?? '').trim()
}

function messageFaintedTermName(message: string): string {
  const trimmed = message.trim()
  const match = /^(.+?)\s+fainted\.?$/i.exec(trimmed)
  if (match?.[1]) {
    return match[1].trim()
  }
  return trimmed
}

function resolveSideUsername(battle: BattleState, playerId: string): string {
  if (battle.playerA.playerId === playerId) {
    return battle.playerA.username
  }
  if (battle.playerB.playerId === playerId) {
    return battle.playerB.username
  }
  return 'Opponent'
}

function winnerMessage(battle: BattleState, currentUserId: string): string {
  const winner = battle.winnerPlayerId?.trim() ?? ''
  if (!winner) {
    return 'Battle ended.'
  }
  if (winner === currentUserId) {
    return 'You won the battle!'
  }
  if (isWildPlayer(winner)) {
    return 'You were defeated by the wild encounter.'
  }
  return 'You lost the battle.'
}

export function typingDurationMs(text: string): number {
  return clamp(Math.round(text.length * TYPING_MS_PER_CHAR), MIN_TYPING_MS, MAX_TYPING_MS)
}

export function postTypingHoldMs(text: string, blocking: boolean): number {
  if (!blocking) {
    return NON_BLOCK_HOLD_MS
  }
  return clamp(Math.round(text.length * BLOCK_HOLD_MS_PER_CHAR), MIN_BLOCK_HOLD_MS, MAX_BLOCK_HOLD_MS)
}

export function syncNotificationCursor(
  cursor: BattleNotificationCursor | null,
  battle: BattleState,
): BattleNotificationCursor {
  if (!cursor || cursor.battleId !== battle.battleId) {
    return {
      battleId: battle.battleId,
      nextEventIndex: battle.events.length,
      joinAnnounced: false,
    }
  }

  if (cursor.nextEventIndex > battle.events.length) {
    return {
      ...cursor,
      nextEventIndex: battle.events.length,
    }
  }

  return cursor
}

export function createJoinNotification(cursor: BattleNotificationCursor): {
  cursor: BattleNotificationCursor
  notification: BattleNotification | null
} {
  if (cursor.joinAnnounced) {
    return { cursor, notification: null }
  }

  return {
    cursor: {
      ...cursor,
      joinAnnounced: true,
    },
    notification: {
      id: `join:${cursor.battleId}`,
      text: 'You joined the battle!',
      kind: 'join',
      blocking: true,
    },
  }
}

export function createLocalMoveNotification(moveName: string, idSeed: string): BattleNotification {
  const safeMove = moveName.trim() || 'an ability'
  return {
    id: `local-move:${idSeed}`,
    text: `You choose ${safeMove}!`,
    kind: 'local_move',
    blocking: true,
  }
}

export function collectEventNotifications(params: {
  battle: BattleState
  currentUserId: string
  cursor: BattleNotificationCursor
  suppressSelfMoveNames?: string[]
}): {
  cursor: BattleNotificationCursor
  notifications: BattleNotification[]
  remainingSuppressedSelfMoveNames: string[]
} {
  const { battle, currentUserId } = params
  const cursor = syncNotificationCursor(params.cursor, battle)
  const suppressions = [...(params.suppressSelfMoveNames ?? [])]
  const notifications: BattleNotification[] = []

  for (let i = cursor.nextEventIndex; i < battle.events.length; i += 1) {
    const event = battle.events[i]
    const key = eventKey(battle.battleId, event, i)

    if (event.type === 'MOVE_USED') {
      const actor = event.actorPlayerId
      const moveName = messageMoveName(event.message) || 'an ability'

      if (actor === currentUserId) {
        if (suppressions.length > 0 && suppressions[0].toLowerCase() === moveName.toLowerCase()) {
          suppressions.shift()
        }
        continue
      }

      if (actor && actor.length > 0) {
        const label = isWildPlayer(actor) ? `Wild ${resolveSideUsername(battle, actor)}` : 'Opponent'
        notifications.push({
          id: `enemy-move:${key}`,
          text: `${label} used ${moveName}!`,
          kind: 'enemy_move',
          blocking: true,
          sourceEventKey: key,
        })
      }
      continue
    }

    if (event.type === 'TERM_FAINTED') {
      const termName = messageFaintedTermName(event.message)
      notifications.push({
        id: `faint:${key}`,
        text: `${termName} has fainted!`,
        kind: 'faint',
        blocking: true,
        sourceEventKey: key,
      })
      continue
    }

    if (event.type === 'SWITCH_REQUIRED') {
      const text = event.actorPlayerId === currentUserId ? 'Choose a replacement term!' : 'Opponent must choose a replacement term.'
      notifications.push({
        id: `switch:${key}`,
        text,
        kind: 'switch_required',
        blocking: true,
        sourceEventKey: key,
      })
      continue
    }

    if (event.type === 'BATTLE_COMPLETED') {
      notifications.push({
        id: `result:${key}`,
        text: winnerMessage(battle, currentUserId),
        kind: 'battle_result',
        blocking: true,
        sourceEventKey: key,
      })
    }
  }

  return {
    cursor: {
      ...cursor,
      nextEventIndex: battle.events.length,
    },
    notifications,
    remainingSuppressedSelfMoveNames: suppressions,
  }
}

export function buildNotificationSchedule(
  notifications: BattleNotification[],
  startAtMs = 0,
): NotificationScheduleWindow[] {
  let currentStart = startAtMs
  const windows: NotificationScheduleWindow[] = []

  for (const item of notifications) {
    const typingDoneMs = currentStart + typingDurationMs(item.text)
    const endMs = typingDoneMs + postTypingHoldMs(item.text, item.blocking)
    windows.push({
      id: item.id,
      startMs: currentStart,
      typingDoneMs,
      endMs,
      blocking: item.blocking,
    })
    currentStart = endMs
  }

  return windows
}
