import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { BattleScenePage } from './pages/BattleScenePage'
import { LoginPage } from './pages/LoginPage'
import { ProtectedWorldPage } from './pages/ProtectedWorldPage'

function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/world" element={<ProtectedWorldPage />} />
        <Route path="/battle/:battleId" element={<BattleScenePage />} />
        <Route path="*" element={<Navigate to="/world" replace />} />
        <Route path="/login" element={<LoginPage />} />
      </Routes>
    </BrowserRouter>
  )
}

export default App
