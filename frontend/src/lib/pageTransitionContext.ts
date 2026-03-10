import { createContext } from 'react'
import type { TransitionPhase } from './pageTransitionMachine.js'

export type PageTransitionContextValue = {
  phase: TransitionPhase
  label: string
  token: string | null
  isTransitioning: boolean
  beginCover: (label: string) => Promise<string>
  markRouteReady: (token: string) => boolean
  abortTransition: (token: string) => boolean
}

export const PageTransitionContext = createContext<PageTransitionContextValue | null>(null)
