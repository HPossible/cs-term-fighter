import { useEffect, useMemo, useRef, useState } from 'react'
import type { BattleSideState, BattleState, BattleTermState } from '../types/battle.js'

const LOSS_HP_PER_SECOND = 90
const GAIN_HP_PER_SECOND = 220
const SNAP_EPSILON = 0.01

export function clampHp(value: number, maxHp: number): number {
  if (!Number.isFinite(value)) {
    return 0
  }
  const boundedMax = Math.max(0, maxHp)
  if (value < 0) {
    return 0
  }
  if (value > boundedMax) {
    return boundedMax
  }
  return value
}

export function termAnimationKey(sidePlayerId: string, term: BattleTermState, index: number): string {
  const stableID = term.ownedTermId || term.termKey || term.name || `term-${index}`
  return `${sidePlayerId}:${stableID}`
}

export function stepAnimatedHp(current: number, target: number, deltaSeconds: number): number {
  const safeCurrent = Math.max(0, current)
  const safeTarget = Math.max(0, target)

  if (Math.abs(safeTarget - safeCurrent) <= SNAP_EPSILON) {
    return safeTarget
  }

  const speed = safeTarget < safeCurrent ? LOSS_HP_PER_SECOND : GAIN_HP_PER_SECOND
  const maxStep = speed * Math.max(deltaSeconds, 0)

  if (safeTarget < safeCurrent) {
    return Math.max(safeTarget, safeCurrent - maxStep)
  }

  return Math.min(safeTarget, safeCurrent + maxStep)
}

type HpTargetMap = Record<string, number>
type HpDisplayMap = Record<string, number>

function collectTargets(battle: BattleState): HpTargetMap {
  const targets: HpTargetMap = {}

  const collectSide = (side: BattleSideState) => {
    side.terms.forEach((term, index) => {
      const key = termAnimationKey(side.playerId, term, index)
      targets[key] = clampHp(term.hp, term.maxHp)
    })
  }

  collectSide(battle.playerA)
  collectSide(battle.playerB)
  return targets
}

function copySideWithDisplayHP(side: BattleSideState, hpByKey: HpDisplayMap): BattleSideState {
  return {
    ...side,
    terms: side.terms.map((term, index) => {
      const key = termAnimationKey(side.playerId, term, index)
      const displayHP = clampHp(hpByKey[key] ?? term.hp, term.maxHp)
      return {
        ...term,
        hp: Math.round(displayHP),
      }
    }),
  }
}

export function buildAnimatedBattleState(battle: BattleState | null, hpByKey: HpDisplayMap): BattleState | null {
  if (!battle) {
    return null
  }

  return {
    ...battle,
    playerA: copySideWithDisplayHP(battle.playerA, hpByKey),
    playerB: copySideWithDisplayHP(battle.playerB, hpByKey),
  }
}

export function useAnimatedBattleHP(battle: BattleState | null): BattleState | null {
  const [displayMap, setDisplayMap] = useState<HpDisplayMap>({})
  const targetsRef = useRef<HpTargetMap>({})
  const displayRef = useRef<HpDisplayMap>({})
  const rafRef = useRef<number | null>(null)

  useEffect(() => {
    if (!battle) {
      targetsRef.current = {}
      displayRef.current = {}
      return
    }

    const nextTargets = collectTargets(battle)
    targetsRef.current = nextTargets

    const nextDisplay: HpDisplayMap = {}
    for (const [key, target] of Object.entries(nextTargets)) {
      const current = displayRef.current[key]
      nextDisplay[key] = current == null ? target : Math.max(0, current)
    }

    displayRef.current = nextDisplay
  }, [battle])

  useEffect(() => {
    if (!battle) {
      return
    }

    let cancelled = false
    let lastFrame = performance.now()

    const tick = (now: number) => {
      if (cancelled) {
        return
      }

      const dt = Math.max(0, Math.min(0.1, (now - lastFrame) / 1000))
      lastFrame = now

      const targets = targetsRef.current
      const current = displayRef.current
      const next: HpDisplayMap = { ...current }

      let changed = false
      for (const [key, target] of Object.entries(targets)) {
        const value = next[key] ?? target
        const stepped = stepAnimatedHp(value, target, dt)
        const clamped = clampHp(stepped, Math.max(target, value, 0))
        if (Math.abs(clamped - value) > SNAP_EPSILON) {
          next[key] = clamped
          changed = true
        } else if (value !== target) {
          next[key] = target
          changed = true
        }
      }

      if (changed) {
        displayRef.current = next
        setDisplayMap(next)
        rafRef.current = window.requestAnimationFrame(tick)
      } else {
        rafRef.current = null
      }
    }

    if (rafRef.current != null) {
      window.cancelAnimationFrame(rafRef.current)
    }
    rafRef.current = window.requestAnimationFrame(tick)

    return () => {
      cancelled = true
      if (rafRef.current != null) {
        window.cancelAnimationFrame(rafRef.current)
        rafRef.current = null
      }
    }
  }, [battle])

  return useMemo(() => buildAnimatedBattleState(battle, displayMap), [battle, displayMap])
}
