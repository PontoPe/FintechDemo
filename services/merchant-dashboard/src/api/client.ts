import type {
  DashboardStats,
  LoginResponse,
  TransactionDetail,
  TransactionListResponse,
} from './types'

// All API calls go through this single module.
// Benefits:
//   1. The Authorization header is attached in one place — not scattered across components.
//   2. If the backend URL changes, you change one line here, not 10 components.
//   3. Error handling is centralized.
//
// We don't use Axios or React Query here — plain fetch is fine for learning
// and keeps the dependency count low.

// The token is passed in as a parameter rather than read from a global.
// This keeps the API client stateless and easier to test.
// The AuthContext (which holds the token) calls these functions.

const BASE = '/api/v1' // Vite proxies this to http://localhost:8081

function authHeaders(token: string): HeadersInit {
  return {
    'Content-Type': 'application/json',
    Authorization: `Bearer ${token}`,
  }
}

// A generic helper that throws on non-2xx responses.
// Without this, fetch() only throws on network errors (no internet, DNS failure),
// not on 4xx/5xx responses. A 401 would silently return with ok: false.
async function apiFetch<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(url, options)
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: res.statusText }))
    throw new Error(body.error ?? `Request failed: ${res.status}`)
  }
  return res.json() as Promise<T>
}

export async function login(email: string, password: string): Promise<LoginResponse> {
  return apiFetch<LoginResponse>(`${BASE}/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  })
}

export async function getStats(token: string): Promise<DashboardStats> {
  return apiFetch<DashboardStats>(`${BASE}/dashboard/stats`, {
    headers: authHeaders(token),
  })
}

export async function getTransactions(
  token: string,
  params: { q?: string; limit?: number; offset?: number }
): Promise<TransactionListResponse> {
  const query = new URLSearchParams()
  if (params.q) query.set('q', params.q)
  if (params.limit) query.set('limit', String(params.limit))
  if (params.offset) query.set('offset', String(params.offset))

  const qs = query.toString() ? `?${query}` : ''
  return apiFetch<TransactionListResponse>(`${BASE}/dashboard/transactions${qs}`, {
    headers: authHeaders(token),
  })
}

export async function getTransactionDetail(
  token: string,
  id: string
): Promise<TransactionDetail> {
  return apiFetch<TransactionDetail>(`${BASE}/dashboard/transactions/${id}`, {
    headers: authHeaders(token),
  })
}
