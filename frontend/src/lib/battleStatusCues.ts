import type { BattleMove, BattlePoisonState, BattleTermState } from '../types/battle.js'

export type BattleStatusCue = {
  id: string
  label: string
  tooltip: string
}

function normalizeTermKey(value: string | undefined): string {
  const raw = (value ?? '').trim().toLowerCase()
  if (raw === 'c++' || raw === 'cplusplus' || raw === 'c-plus-plus') {
    return 'cpp'
  }
  return raw
}

function nextPoisonTick(poison: BattlePoisonState): number {
  const sequence = Array.isArray(poison.sequence) ? poison.sequence : []
  const index = Number.isFinite(poison.index) ? Math.max(0, Math.floor(poison.index ?? 0)) : 0
  if (index < 0 || index >= sequence.length) {
    return 0
  }
  const value = sequence[index]
  return Number.isFinite(value) ? Math.max(0, Math.floor(value)) : 0
}

function comboBonusForMove(moves: BattleMove[], requiredPrevSlot: number): number {
  for (const move of moves) {
    for (const effect of move.effects ?? []) {
      if (effect.type !== 'BONUS_IF_PREV_SLOT') {
        continue
      }
      if ((effect.requiredPrevSlot ?? 0) === requiredPrevSlot) {
        return Math.max(0, effect.bonusDamage ?? 0)
      }
    }
  }
  return 0
}

export function resolveBattleStatusCues(term: BattleTermState | null): BattleStatusCue[] {
  if (!term) {
    return []
  }

  const cues: BattleStatusCue[] = []
  const key = normalizeTermKey(term.termKey || term.name)
  const volatile = term.volatile

  if (key === 'react' && volatile?.lastSuccessfulMoveSlot === 2) {
    cues.push({
      id: 'react-repeat-cast',
      label: 'Repeat+',
      tooltip: 'repeated cast extra damage',
    })
  }

  const poisons = volatile?.poisons ?? []
  if (poisons.length > 0) {
    poisons.forEach((poison, index) => {
      cues.push({
        id: `poison-${index + 1}`,
        label: `Poison ${index + 1}`,
        tooltip: `poison damage: ${nextPoisonTick(poison)}`,
      })
    })
  }

  if (key === 'cpp') {
    if (volatile?.lastSuccessfulMoveSlot === 4) {
      const bonus = comboBonusForMove(term.moves, 4)
      const suffix = bonus > 0 ? ` util2 +${bonus}` : ' util2'
      cues.push({
        id: 'cpp-combo-next-2',
        label: 'Combo Ready',
        tooltip: `next combo:${suffix}`,
      })
    } else if (volatile?.lastSuccessfulMoveSlot === 2) {
      const bonus = comboBonusForMove(term.moves, 2)
      const suffix = bonus > 0 ? ` util1 +${bonus}` : ' util1'
      cues.push({
        id: 'cpp-combo-next-1',
        label: 'Combo Ready',
        tooltip: `next combo:${suffix}`,
      })
    }
  }

  if (key === 'java' && (volatile?.nextDamageMultiplier ?? 1) > 1) {
    const multiplier = Math.max(2, Math.floor(volatile?.nextDamageMultiplier ?? 2))
    cues.push({
      id: 'java-double-next',
      label: `x${multiplier} Next`,
      tooltip: multiplier === 2 ? 'next damage double' : `next damage x${multiplier}`,
    })
  }

  if (key === 'claude' && (volatile?.routineStacks ?? 0) > 0) {
    cues.push({
      id: 'claude-stacks',
      label: `${volatile?.routineStacks ?? 0} stacks`,
      tooltip: `${volatile?.routineStacks ?? 0} stacks`,
    })
  }

  return cues
}
