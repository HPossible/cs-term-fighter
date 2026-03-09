import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { getAuthMe, logoutAuth, type AuthUser } from './battleApi.js'
import { AuthContext, type AuthContextValue } from './authContext.js'

type AuthProviderProps = {
  children: ReactNode
}

export function AuthProvider({ children }: AuthProviderProps) {
  const [user, setUser] = useState<AuthUser | null>(null)
  const [loading, setLoading] = useState(true)

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const me = await getAuthMe()
      setUser(me)
    } catch {
      setUser(null)
    } finally {
      setLoading(false)
    }
  }, [])

  const logout = useCallback(async () => {
    try {
      await logoutAuth()
    } finally {
      setUser(null)
    }
  }, [])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const value = useMemo<AuthContextValue>(() => ({
    user,
    loading,
    refresh,
    logout,
  }), [loading, logout, refresh, user])

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
