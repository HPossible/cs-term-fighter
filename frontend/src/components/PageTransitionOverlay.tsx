import { usePageTransition } from '../lib/pageTransitionHooks'
import '../styles/pageTransition.css'

function statusText(label: string): string {
  const trimmed = label.trim()
  if (trimmed.length > 0) {
    return trimmed
  }
  return 'Loading...'
}

export function PageTransitionOverlay() {
  const { phase, label, isTransitioning } = usePageTransition()

  if (!isTransitioning) {
    return null
  }

  const showStatus = phase === 'covered_waiting' && label.trim().length > 0
  const className = `page-transition-overlay ${phase} ${showStatus ? 'show-status' : ''}`

  return (
    <div className={className} aria-live="polite" aria-busy="true">
      <div className="page-transition-curtain page-transition-curtain-left" />
      <div className="page-transition-curtain page-transition-curtain-right" />

      <div className="page-transition-status" role="status">
        <div className="page-transition-spinner" aria-hidden="true" />
        <p>{statusText(label)}</p>
        <div className="page-transition-dots" aria-hidden="true">
          <span />
          <span />
          <span />
        </div>
      </div>
    </div>
  )
}
