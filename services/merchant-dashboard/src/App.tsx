import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom'
import { AuthProvider } from './auth/AuthContext'
import ProtectedRoute from './auth/ProtectedRoute'
import LoginPage from './pages/LoginPage'
import DashboardPage from './pages/DashboardPage'
import TransactionDetailPage from './pages/TransactionDetailPage'
import SimulatorPage from './pages/SimulatorPage'

// App.tsx is the composition root — it wires together routing and context.
// It shouldn't contain any business logic of its own.
//
// BrowserRouter: uses the browser's History API for navigation (real URLs like
// /dashboard). The alternative, HashRouter, uses URLs like /#/dashboard — useful
// for static file hosting that can't handle deep links, but uglier.
//
// AuthProvider wraps everything so any component in the tree can call useAuth().
// It lives outside the Routes so auth state persists across route changes.
export default function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <Routes>
          {/* Redirect root to dashboard; ProtectedRoute handles the auth check */}
          <Route path="/" element={<Navigate to="/dashboard" replace />} />

          <Route path="/login" element={<LoginPage />} />

          <Route
            path="/dashboard"
            element={
              <ProtectedRoute>
                <DashboardPage />
              </ProtectedRoute>
            }
          />

          <Route
            path="/dashboard/transactions/:id"
            element={
              <ProtectedRoute>
                <TransactionDetailPage />
              </ProtectedRoute>
            }
          />

          <Route
            path="/simulator"
            element={
              <ProtectedRoute>
                <SimulatorPage />
              </ProtectedRoute>
            }
          />
        </Routes>
      </AuthProvider>
    </BrowserRouter>
  )
}
