import { useEffect, useState } from 'react'
import { Navigate } from 'react-router-dom'
import { WorldPage } from './WorldPage'

export function ProtectedWorldPage() {
  const [status, setStatus] = useState<'checking' | 'authed' | 'unauth'>('checking')

  useEffect(() => {
    const apiBase = (import.meta.env.VITE_API_BASE_URL as string | undefined)?.replace(/\/$/, '') || 'http://localhost:3001'
    fetch(`${apiBase}/auth/me`, { credentials: 'include' })
      .then((response) => {
        if (response.ok) {
          setStatus('authed')
          return
        }
        setStatus('unauth')
      })
      .catch(() => setStatus('unauth'))
  }, [])

  if (status === 'checking') {
    return null
  }
  if (status === 'unauth') {
    return <Navigate to="/login" replace />
  }
  return <WorldPage />
}
