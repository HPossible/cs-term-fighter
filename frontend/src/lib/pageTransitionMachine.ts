export type TransitionPhase = 'idle' | 'covering' | 'covered_waiting' | 'uncovering'

export type TransitionState = {
  phase: TransitionPhase
  token: string | null
  label: string
  coveredAtMs: number | null
}

export function createIdleTransitionState(): TransitionState {
  return {
    phase: 'idle',
    token: null,
    label: '',
    coveredAtMs: null,
  }
}

export function beginCoveringTransition(
  current: TransitionState,
  token: string,
  label: string,
): TransitionState | null {
  if (current.phase !== 'idle') {
    return null
  }

  return {
    phase: 'covering',
    token,
    label,
    coveredAtMs: null,
  }
}

export function markTransitionCovered(
  current: TransitionState,
  token: string,
  coveredAtMs: number,
): TransitionState | null {
  if (current.phase !== 'covering' || current.token !== token) {
    return null
  }

  return {
    phase: 'covered_waiting',
    token,
    label: current.label,
    coveredAtMs,
  }
}

export function beginUncoveringTransition(current: TransitionState, token: string): TransitionState | null {
  if (current.phase !== 'covered_waiting' || current.token !== token) {
    return null
  }

  return {
    phase: 'uncovering',
    token,
    label: current.label,
    coveredAtMs: current.coveredAtMs,
  }
}

export function completeTransition(current: TransitionState, token: string): TransitionState | null {
  if (current.phase !== 'uncovering' || current.token !== token) {
    return null
  }
  return createIdleTransitionState()
}

export function minCoverHoldRemainingMs(
  current: TransitionState,
  nowMs: number,
  minHoldMs: number,
): number {
  if (current.phase !== 'covered_waiting' || current.coveredAtMs == null) {
    return 0
  }

  const elapsed = nowMs - current.coveredAtMs
  if (elapsed >= minHoldMs) {
    return 0
  }

  return minHoldMs - elapsed
}

export function isMatchingCoveredTransition(current: TransitionState, token: string): boolean {
  return current.phase === 'covered_waiting' && current.token === token
}
