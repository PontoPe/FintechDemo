// BNPL Engine API client — talks to port 8080 via the /bnpl Vite proxy.
// This is a separate client from client.ts because the BNPL engine is a
// different service: no auth required, different base URL, different response shapes.

const BASE = '/bnpl/api/v1'

// ── Types ────────────────────────────────────────────────────────────────────

export interface BnplOrder {
  id: string
  merchant_id: string
  customer_id: string
  total_cents: number
  currency: string
  status: 'active' | 'completed' | 'defaulted' | 'cancelled'
  num_installments: number
  created_at: string
}

export interface BnplInstallment {
  id: string
  order_id: string
  installment_num: number
  amount_cents: number
  due_date: string
  status: 'pending' | 'paid' | 'overdue' | 'cancelled'
  paid_at?: string
  created_at: string
}

export interface OrderWithInstallments {
  order: BnplOrder
  installments: BnplInstallment[]
}

export interface PayResult {
  installment: BnplInstallment
  order: BnplOrder
}

// Seeded merchants and customers — these match scripts/seed.sql exactly.
// In a real app you'd fetch these from the API, but for a simulator
// hardcoding the seed data is fine and keeps it snappy.
export const MERCHANTS = [
  { id: 'a1111111-1111-1111-1111-111111111111', name: 'Acme Electronics' },
  { id: 'b2222222-2222-2222-2222-222222222222', name: 'Fashion Forward' },
]

export const CUSTOMERS = [
  { id: 'c1111111-1111-1111-1111-111111111111', name: 'Alice Johnson' },
  { id: 'c2222222-2222-2222-2222-222222222222', name: 'Bob Smith' },
  { id: 'c3333333-3333-3333-3333-333333333333', name: 'Carol Williams' },
]

// ── Helpers ───────────────────────────────────────────────────────────────────

async function bnplFetch<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(url, options)
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: res.statusText }))
    // Attach the HTTP status so callers can tell a 409 (double pay) from a
    // 422 (wrong amount) and show the right error message.
    const err = new Error(body.error ?? `Request failed: ${res.status}`) as Error & { status: number }
    err.status = res.status
    throw err
  }
  return res.json() as Promise<T>
}

// ── API calls ─────────────────────────────────────────────────────────────────

export async function createOrder(
  merchantId: string,
  customerId: string,
  totalCents: number,
  numInstallments: number,
): Promise<OrderWithInstallments> {
  return bnplFetch<OrderWithInstallments>(`${BASE}/orders`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      merchant_id: merchantId,
      customer_id: customerId,
      total_cents: totalCents,
      num_installments: numInstallments,
    }),
  })
}

export async function payInstallment(
  installmentId: string,
  amountCents: number,
): Promise<PayResult> {
  return bnplFetch<PayResult>(`${BASE}/installments/${installmentId}/pay`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ amount_cents: amountCents }),
  })
}

export async function getMerchantOrders(merchantId: string): Promise<BnplOrder[]> {
  return bnplFetch<BnplOrder[]>(`${BASE}/merchants/${merchantId}/orders`)
}
