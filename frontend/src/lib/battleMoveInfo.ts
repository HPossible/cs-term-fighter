import type { BattleMove, BattleMoveEffect } from '../types/battle.js'

function formatSequence(sequence: number[] | undefined): string {
  if (!Array.isArray(sequence) || sequence.length === 0) {
    return ''
  }
  return sequence.map((value) => Math.max(0, Math.floor(value))).join(' / ')
}

function describeEffect(effect: BattleMoveEffect): string | null {
  switch (effect.type) {
    case 'HEAL_FIXED':
      return `Heal ${Math.max(0, effect.amount ?? 0)}`
    case 'POISON_SEQUENCE':
      if ((effect.uniqueStatusKey ?? '').trim().length > 0) {
        return `Poison ticks: ${formatSequence(effect.sequence)} (non-stackable)`
      }
      return `Poison ticks: ${formatSequence(effect.sequence)}`
    case 'BONUS_IF_PREV_SLOT':
      return `Combo: after util${Math.max(1, effect.requiredPrevSlot ?? 1)} +${Math.max(0, effect.bonusDamage ?? 0)} damage`
    case 'GAIN_ROUTINE_STACK':
      return `Gain ${Math.max(1, effect.amount ?? 1)} stack (max ${Math.max(1, effect.maxStacks ?? 3)}) on hit`
    case 'CONSUME_ROUTINE_BONUS':
      return `Consume stacks: +${Math.max(0, effect.bonusPerStack ?? 0)} damage each`
    case 'SET_NEXT_DAMAGE_MULTIPLIER':
      if ((effect.maxMultiplier ?? 0) > 1) {
        return `Next damaging move x${Math.max(1, effect.multiplier ?? 1)} (stacks to x${Math.max(2, effect.maxMultiplier ?? 2)})`
      }
      return `Next damaging move x${Math.max(1, effect.multiplier ?? 1)}`
    case 'ROLLBACK_PREV_TURN_HP':
      return 'Rollback to previous turn-start HP, then rebound 50% of restored HP as damage'
    case 'DRAIN_FROM_DAMAGE':
      return `Drain heal: ${Math.max(1, effect.multiplier ?? 1)}x dealt damage`
    default:
      return null
  }
}

export function describeBattleMove(move: BattleMove): string[] {
  const lines: string[] = [
    `Damage ${Math.max(0, move.power)} | Acc ${Math.max(0, move.accuracy)}% | PP ${Math.max(0, move.remaining)}`,
  ]

  const effectLines = (move.effects ?? [])
    .map((effect) => describeEffect(effect))
    .filter((line): line is string => typeof line === 'string' && line.trim().length > 0)

  if (effectLines.length === 0) {
    lines.push('Simple damaging utility')
    return lines
  }
  return [...lines, ...effectLines]
}

export function toggleMoveHelp(currentMoveId: string | null, clickedMoveId: string): string | null {
  if (currentMoveId === clickedMoveId) {
    return null
  }
  return clickedMoveId
}
