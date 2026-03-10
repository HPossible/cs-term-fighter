import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import {
  beginCoveringTransition,
  beginUncoveringTransition,
  completeTransition,
  createIdleTransitionState,
  isMatchingCoveredTransition,
  markTransitionCovered,
  minCoverHoldRemainingMs,
  type TransitionState,
} from './pageTransitionMachine'
import { PageTransitionContext, type PageTransitionContextValue } from './pageTransitionContext'

const COVER_DURATION_MS = 900
const MIN_COVER_HOLD_MS = 1000
const STATUS_CLEAR_BEFORE_UNCOVER_MS = 260
const UNCOVER_DURATION_MS = 900
const SAFETY_TIMEOUT_MS = 12000

type TimerKey = 'coverTimer' | 'revealTimer' | 'uncoverTimer' | 'safetyTimer'

type TransitionTimers = Record<TimerKey, number | null>

function nextToken(sequence: number): string {
  return `pt-${Date.now()}-${sequence}`
}

export function PageTransitionProvider({ children }: { children: ReactNode }) {
  const [transition, setTransition] = useState<TransitionState>(createIdleTransitionState)
  const transitionRef = useRef<TransitionState>(transition)
  const timersRef = useRef<TransitionTimers>({
    coverTimer: null,
    revealTimer: null,
    uncoverTimer: null,
    safetyTimer: null,
  })
  const activeCoverResolveRef = useRef<((token: string) => void) | null>(null)
  const tokenSeqRef = useRef(1)

  const commitTransition = useCallback((next: TransitionState) => {
    transitionRef.current = next
    setTransition(next)
  }, [])

  const clearTimer = useCallback((key: TimerKey) => {
    const timerID = timersRef.current[key]
    if (timerID != null) {
      window.clearTimeout(timerID)
      timersRef.current[key] = null
    }
  }, [])

  const clearAllTimers = useCallback(() => {
    clearTimer('coverTimer')
    clearTimer('revealTimer')
    clearTimer('uncoverTimer')
    clearTimer('safetyTimer')
  }, [clearTimer])

  const scheduleUncover = useCallback(
    (token: string, enforceMinHold: boolean) => {
      const snapshot = transitionRef.current
      if (!isMatchingCoveredTransition(snapshot, token)) {
        return false
      }

      clearTimer('revealTimer')
      const waitMs = enforceMinHold
        ? minCoverHoldRemainingMs(snapshot, performance.now(), MIN_COVER_HOLD_MS)
        : 0

      timersRef.current.revealTimer = window.setTimeout(() => {
        const current = transitionRef.current
        if (!isMatchingCoveredTransition(current, token)) {
          return
        }

        // Hide loading status briefly while still fully covered before uncover starts.
        if (current.label.trim().length > 0) {
          commitTransition({ ...current, label: '' })
          timersRef.current.revealTimer = window.setTimeout(() => {
            const latest = transitionRef.current
            const uncovering = beginUncoveringTransition(latest, token)
            if (!uncovering) {
              return
            }
            commitTransition(uncovering)
          }, STATUS_CLEAR_BEFORE_UNCOVER_MS)
          return
        }

        const uncovering = beginUncoveringTransition(current, token)
        if (!uncovering) {
          return
        }
        commitTransition(uncovering)
      }, waitMs)

      return true
    },
    [clearTimer, commitTransition],
  )

  const beginCover = useCallback(
    async (label: string) => {
      const current = transitionRef.current
      if (current.phase !== 'idle') {
        throw new Error('Transition already in progress')
      }

      const token = nextToken(tokenSeqRef.current)
      tokenSeqRef.current += 1

      const covering = beginCoveringTransition(current, token, label)
      if (!covering) {
        throw new Error('Unable to start transition')
      }

      activeCoverResolveRef.current = null
      commitTransition(covering)

      return new Promise<string>((resolve) => {
        activeCoverResolveRef.current = resolve
      })
    },
    [commitTransition],
  )

  const markRouteReady = useCallback(
    (token: string) => {
      return scheduleUncover(token, true)
    },
    [scheduleUncover],
  )

  const abortTransition = useCallback(
    (token: string) => {
      const current = transitionRef.current

      if (current.phase === 'covering' && current.token === token) {
        const covered = markTransitionCovered(current, token, performance.now())
        if (!covered) {
          return false
        }

        commitTransition(covered)
        const resolve = activeCoverResolveRef.current
        activeCoverResolveRef.current = null
        resolve?.(token)
        return scheduleUncover(token, true)
      }

      return scheduleUncover(token, true)
    },
    [commitTransition, scheduleUncover],
  )

  useEffect(() => {
    clearTimer('coverTimer')
    clearTimer('uncoverTimer')
    clearTimer('safetyTimer')

    const token = transition.token
    if (!token) {
      return
    }

    if (transition.phase === 'covering') {
      timersRef.current.coverTimer = window.setTimeout(() => {
        const current = transitionRef.current
        const covered = markTransitionCovered(current, token, performance.now())
        if (!covered) {
          return
        }

        commitTransition(covered)
        const resolve = activeCoverResolveRef.current
        activeCoverResolveRef.current = null
        resolve?.(token)
      }, COVER_DURATION_MS)
      return
    }

    if (transition.phase === 'covered_waiting') {
      timersRef.current.safetyTimer = window.setTimeout(() => {
        scheduleUncover(token, false)
      }, SAFETY_TIMEOUT_MS)
      return
    }

    if (transition.phase === 'uncovering') {
      timersRef.current.uncoverTimer = window.setTimeout(() => {
        const current = transitionRef.current
        const idle = completeTransition(current, token)
        if (!idle) {
          return
        }
        commitTransition(idle)
      }, UNCOVER_DURATION_MS)
    }
  }, [clearTimer, commitTransition, scheduleUncover, transition.phase, transition.token])

  useEffect(() => {
    return () => {
      clearAllTimers()
      activeCoverResolveRef.current = null
    }
  }, [clearAllTimers])

  const value: PageTransitionContextValue = {
    phase: transition.phase,
    label: transition.label,
    token: transition.token,
    isTransitioning: transition.phase !== 'idle',
    beginCover,
    markRouteReady,
    abortTransition,
  }

  return <PageTransitionContext.Provider value={value}>{children}</PageTransitionContext.Provider>
}
