import { Navigate } from 'react-router-dom'
import { useAuth } from './AuthContext'
import type { ReactNode } from 'react'

// ProtectedRoute wraps pages that require authentication.
// If the user has no token, it redirects to /login instead of rendering the page.
//
// Usage in App.tsx:
//   <Route path="/dashboard" element={<ProtectedRoute><DashboardPage /></ProtectedRoute>} />
//
// This pattern keeps auth logic out of individual pages — DashboardPage doesn't
// need to know about auth at all, it just renders its content.
export default function ProtectedRoute({ children }: { children: ReactNode }) {
  const { auth } = useAuth()

  if (!auth) {
    // replace: true means the /login redirect replaces the current history entry.
    // So hitting Back after login doesn't send the user to /dashboard before they
    // were authenticated — it takes them wherever they were before /dashboard.
    return <Navigate to="/login" replace />
  }

  return <>{children}</>
}
