import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import type { ReactElement } from 'react'
import { PageTransitionOverlay } from './components/PageTransitionOverlay'
import { AudioSettingsProvider } from './lib/audioSettings'
import { AuthProvider } from './lib/auth'
import { useAuth } from './lib/authHooks'
import { PageTransitionProvider } from './lib/pageTransition'
import { BattleScenePage } from './pages/BattleScenePage'
import { WorldPage } from './pages/WorldPage'
import { LoginPage } from './pages/LoginPage'

function ProtectedRoute({ children }: { children: ReactElement }) {
  const { user, loading } = useAuth()
  if (loading) {
    return <main style={{ padding: '2rem' }}>Checking session...</main>
  }
  if (!user) {
    return <Navigate to="/login" replace />
  }
  return children
}

function LoginRoute() {
  const { user, loading } = useAuth()
  if (loading) {
    return <main style={{ padding: '2rem' }}>Checking session...</main>
  }
  if (user) {
    return <Navigate to="/world" replace />
  }
  return <LoginPage />
}

function DefaultRoute() {
  const { user, loading } = useAuth()
  if (loading) {
    return <main style={{ padding: '2rem' }}>Checking session...</main>
  }
  return <Navigate to={user ? '/world' : '/login'} replace />
}

function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <AudioSettingsProvider>
          <PageTransitionProvider>
            <Routes>
              <Route path="/login" element={<LoginRoute />} />
              <Route path="/world" element={<ProtectedRoute><WorldPage /></ProtectedRoute>} />
              <Route path="/battle/:battleId" element={<ProtectedRoute><BattleScenePage /></ProtectedRoute>} />
              <Route path="*" element={<DefaultRoute />} />
            </Routes>
            <PageTransitionOverlay />
          </PageTransitionProvider>
        </AudioSettingsProvider>
      </AuthProvider>
    </BrowserRouter>
  )
}

export default App
