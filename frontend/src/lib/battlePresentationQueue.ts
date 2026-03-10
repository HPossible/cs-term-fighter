import type { BattleState } from '../types/battle.js'

export type PendingBattlePresentation = {
  battle: BattleState
  releaseOnNotificationId: string | null
}

export function enqueueBattlePresentation(
  queue: PendingBattlePresentation[],
  entry: PendingBattlePresentation,
): PendingBattlePresentation[] {
  return [...queue, entry]
}

export function releaseReadyBattlePresentations(params: {
  queue: PendingBattlePresentation[]
  completedNotificationId?: string | null
}): {
  queue: PendingBattlePresentation[]
  released: BattleState[]
} {
  const { queue, completedNotificationId = null } = params
  let cursor = 0
  const released: BattleState[] = []

  while (cursor < queue.length) {
    const item = queue[cursor]
    const gate = item.releaseOnNotificationId
    const canRelease = gate == null || (completedNotificationId != null && gate === completedNotificationId)
    if (!canRelease) {
      break
    }
    released.push(item.battle)
    cursor += 1
  }

  return {
    queue: queue.slice(cursor),
    released,
  }
}
