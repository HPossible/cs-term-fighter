import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { BattleScenePage } from './pages/BattleScenePage'
import { WorldPage } from './pages/WorldPage'
import { LoginPage } from './pages/LoginPage'

function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/world" element={<WorldPage />} />
        <Route path="/battle/:battleId" element={<BattleScenePage />} />
        <Route path="*" element={<Navigate to="/world" replace />} />
        <Route path="/login" element={<LoginPage />} />
      </Routes>
    </BrowserRouter>
  )
}

export default App