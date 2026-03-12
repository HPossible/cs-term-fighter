import type { BattleMove, BattleMoveEffect } from '../types/battle.js'

function formatSequence(sequence: number[] | undefined): string {
  if (!Array.isArray(sequence) || sequence.length === 0) {
    return ''
  }
  return sequence.map((value) => Math.max(0, Math.floor(value))).join(' / ')
}

function effectByType(move: BattleMove, type: string): BattleMoveEffect | null {
  for (const effect of move.effects ?? []) {
    if (effect.type === type) return effect
  }
  return null
}

function moveNameBySlot(moves: BattleMove[], slot: number): string {
  const fallback = `util${slot}`
  for (const move of moves) {
    if ((move.slot ?? 0) === slot) {
      return move.name
    }
  }
  return fallback
}

function healingAmount(move: BattleMove): number {
  let total = 0
  for (const effect of move.effects ?? []) {
    if (effect.type === 'HEAL_FIXED') {
      total += Math.max(0, effect.amount ?? 0)
    }
  }
  return total
}

export function moveInlineHint(move: BattleMove, moves: BattleMove[]): string {
  const hints: string[] = []
  switch (move.moveId) {
    case 'react-u2':
      hints.push('Extra damage on recast')
      break
    case 'python-u1':
      hints.push('Grants consistent poison')
      break
    case 'python-u2':
      hints.push('Grants growing poison')
      break
    case 'cpp-u1':
      hints.push(`Higher damage after ${moveNameBySlot(moves, 2)}`)
      break
    case 'cpp-u2':
      hints.push(`Higher damage after ${moveNameBySlot(moves, 4)}`)
      break
    case 'cpp-u4':
      hints.push('Combo starter')
      break
    case 'java-u2':
      hints.push('Next hit buffed')
      break
    case 'claude-u1':
    case 'claude-u4':
      hints.push('Gain 1 routine stack')
      break
    case 'claude-u2':
      hints.push('Consume all routine stacks')
      break
    case 'git-u2':
      hints.push('Restore HP & deflect damage')
      break
    case 'gemini-u1':
      hints.push('Drain')
      break
  }

  const heal = healingAmount(move)
  if (heal > 0) {
    hints.push(`Healing +${heal}`)
  }

  return hints.join(' | ')
}

export function describeBattleMove(move: BattleMove, moves: BattleMove[] = []): string[] {
  const details: string[] = []
  switch (move.moveId) {
    case 'react-u2': {
      const combo = effectByType(move, 'BONUS_IF_PREV_SLOT')
      const bonus = Math.max(0, combo?.bonusDamage ?? 0)
      details.push(`Repeated cast bonus: +${bonus} damage.`)
      break
    }
    case 'python-u1': {
      const poison = effectByType(move, 'POISON_SEQUENCE')
      details.push(`Consistent poison over 3 turns: ${formatSequence(poison?.sequence)}.`)
      details.push('Stackable.')
      break
    }
    case 'python-u2': {
      const poison = effectByType(move, 'POISON_SEQUENCE')
      details.push(`Growing poison over 3 turns: ${formatSequence(poison?.sequence)}.`)
      details.push('Unstackable.')
      break
    }
    case 'cpp-u1': {
      const combo = effectByType(move, 'BONUS_IF_PREV_SLOT')
      const bonus = Math.max(0, combo?.bonusDamage ?? 0)
      details.push(`If used after ${moveNameBySlot(moves, 2)}: +${bonus} damage.`)
      details.push('If this move misses: combo breaks.')
      break
    }
    case 'cpp-u2': {
      const combo = effectByType(move, 'BONUS_IF_PREV_SLOT')
      const bonus = Math.max(0, combo?.bonusDamage ?? 0)
      details.push(`If used after ${moveNameBySlot(moves, 4)}: +${bonus} damage.`)
      details.push('If this move misses: combo breaks.')
      break
    }
    case 'cpp-u4':
      details.push(`Starts combo chain for ${moveNameBySlot(moves, 2)}.`)
      break
    case 'java-u2': {
      const buff = effectByType(move, 'SET_NEXT_DAMAGE_MULTIPLIER')
      const multiplier = Math.max(1, buff?.multiplier ?? 1)
      const cap = Math.max(2, buff?.maxMultiplier ?? 2)
      details.push(`Next damaging move deals x${multiplier} damage.`)
      details.push('If buffed move misses, buff is preserved.')
      details.push(`Capped at x${cap}.`)
      break
    }
    case 'claude-u1':
    case 'claude-u4': {
      const gain = effectByType(move, 'GAIN_ROUTINE_STACK')
      details.push(`Gain ${Math.max(1, gain?.amount ?? 1)} Routine stack on hit (max ${Math.max(1, gain?.maxStacks ?? 3)}).`)
      break
    }
    case 'claude-u2': {
      const consume = effectByType(move, 'CONSUME_ROUTINE_BONUS')
      details.push(`Consume all Routine stacks: +${Math.max(0, consume?.bonusPerStack ?? 0)} damage per stack (max ${Math.max(1, consume?.maxStacks ?? 3)}).`)
      break
    }
    case 'git-u2':
      details.push('Restore HP to what it was at the start of your previous turn and deflects 50% of taken damage back to opponent.')
      break
    case 'gemini-u1': {
      const drain = effectByType(move, 'DRAIN_FROM_DAMAGE')
      details.push(`After dealing damage, heal damage dealt x${Math.max(1, drain?.multiplier ?? 1)}.`)
      break
    }
  }

  const heal = healingAmount(move)
  if (heal > 0) {
    details.push(`Healing +${heal} HP.`)
  }

  if (details.length === 0) {
    return ['No extra effects.']
  }
  return details
}

export function toggleMoveHelp(currentMoveId: string | null, clickedMoveId: string): string | null {
  if (currentMoveId === clickedMoveId) {
    return null
  }
  return clickedMoveId
}
