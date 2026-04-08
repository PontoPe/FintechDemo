const BASE = '/bnpl/api/v1'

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
}

export interface OrderWithInstallments {
  order: BnplOrder
  installments: BnplInstallment[]
}

export interface PayResult {
  installment: BnplInstallment
  order: BnplOrder
}

async function apiFetch<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(url, options)
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: res.statusText }))
    const err = new Error(body.error ?? `${res.status}`) as Error & { status: number }
    err.status = res.status
    throw err
  }
  return res.json() as Promise<T>
}

export async function createOrder(
  merchantId: string,
  customerId: string,
  totalCents: number,
  numInstallments: number,
): Promise<OrderWithInstallments> {
  return apiFetch(`${BASE}/orders`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ merchant_id: merchantId, customer_id: customerId, total_cents: totalCents, num_installments: numInstallments }),
  })
}

export async function payInstallment(id: string, amountCents: number): Promise<PayResult> {
  return apiFetch(`${BASE}/installments/${id}/pay`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ amount_cents: amountCents }),
  })
}
