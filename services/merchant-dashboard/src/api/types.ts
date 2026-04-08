// These types mirror the Go models in services/merchant-api/internal/model/model.go.
// TypeScript can't import Go types, so we define them here manually.
// If the Go API changes a field, TypeScript will warn you at compile time everywhere
// that field is used — that's the value of typing your API responses.

export interface LoginResponse {
  token: string
  merchant_id: string
  name: string
  expires_at: string
}

export interface DashboardStats {
  total_orders: number
  active_orders: number
  completed_orders: number
  overdue_orders: number
  total_sales_cents: number
}

export interface Transaction {
  id: string
  customer_name: string
  customer_email: string
  total_cents: number
  status: 'active' | 'completed' | 'defaulted' | 'cancelled'
  num_installments: number
  created_at: string
}

export interface TransactionListResponse {
  transactions: Transaction[]
  limit: number
  offset: number
}

export interface Installment {
  id: string
  installment_num: number
  amount_cents: number
  due_date: string
  status: 'pending' | 'paid' | 'overdue' | 'cancelled'
  paid_at?: string
}

export interface TransactionDetail extends Transaction {
  installments: Installment[]
}
