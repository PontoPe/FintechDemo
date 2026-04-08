import { createContext, useContext, useState, useCallback, type ReactNode } from 'react'
import { login as apiLogin } from '../api/client'
import type { LoginResponse } from '../api/types'

// WHY NOT LOCALSTORAGE?
// localStorage is accessible by any JavaScript running on the page.
// A single XSS vulnerability — one rogue script tag — and every user's token
// is stolen. Attackers can read localStorage with one line: localStorage.getItem('token').
//
// Storing the token in React state (memory) means:
//   + An XSS attack can't steal it (it's not in a DOM-accessible store)
//   - The token disappears on page refresh (the user has to log in again)
//
// In production you'd use an httpOnly cookie: the browser sends it automatically,
// JavaScript can't read it at all, and it survives refresh. But that requires
// backend changes (Set-Cookie header). For this project, in-memory is the right call.

interface AuthState {
  token: string
  merchantId: string
  name: string
}

interface AuthContextValue {
  auth: AuthState | null
  login: (email: string, password: string) => Promise<void>
  logout: () => void
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  // null = not logged in. Storing in useState means it lives only in this
  // component's memory — gone on refresh, inaccessible to other scripts.
  const [auth, setAuth] = useState<AuthState | null>(null)

  const login = useCallback(async (email: string, password: string) => {
    const res: LoginResponse = await apiLogin(email, password)
    setAuth({
      token: res.token,
      merchantId: res.merchant_id,
      name: res.name,
    })
  }, [])

  const logout = useCallback(() => {
    setAuth(null)
  }, [])

  return (
    <AuthContext.Provider value={{ auth, login, logout }}>
      {children}
    </AuthContext.Provider>
  )
}

// useAuth is a custom hook that any component can call to get the current auth state.
// It throws if used outside an AuthProvider — a clear developer error message
// beats a cryptic "cannot read property of undefined".
export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>')
  return ctx
}
