import { useContext } from 'react'
import { PageTransitionContext, type PageTransitionContextValue } from './pageTransitionContext.js'

export function readTransitionToken(locationState: unknown): string | null {
  if (!locationState || typeof locationState !== 'object') {
    return null
  }

  const rawToken = (locationState as Record<string, unknown>).transitionToken
  if (typeof rawToken !== 'string') {
    return null
  }

  const trimmed = rawToken.trim()
  return trimmed.length > 0 ? trimmed : null
}

export function usePageTransition(): PageTransitionContextValue {
  const value = useContext(PageTransitionContext)
  if (!value) {
    throw new Error('usePageTransition must be used within a PageTransitionProvider')
  }
  return value
}
