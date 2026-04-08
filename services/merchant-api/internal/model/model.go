package model

import (
	"time"

	"github.com/google/uuid"
)

// Merchant mirrors the public.merchants table created by the BNPL engine.
// The merchant API reads this table for authentication but never writes to it.
type Merchant struct {
	ID           uuid.UUID `db:"id"`
	Name         string    `db:"name"`
	Email        string    `db:"email"`
	PasswordHash string    `db:"password"` // bcrypt hash stored by the BNPL engine
	CreatedAt    time.Time `db:"created_at"`
}

// LoginRequest is the body sent to POST /api/v1/auth/login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResponse is returned on successful login.
// It contains the JWT the frontend will send on every subsequent request.
type LoginResponse struct {
	Token      string    `json:"token"`
	MerchantID uuid.UUID `json:"merchant_id"`
	Name       string    `json:"name"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// DashboardStats is returned by GET /api/v1/dashboard/stats.
// All numbers are computed with SQL aggregations against Postgres —
// relational databases are excellent at this kind of structured math.
type DashboardStats struct {
	TotalOrders     int `json:"total_orders"`
	ActiveOrders    int `json:"active_orders"`
	CompletedOrders int `json:"completed_orders"`
	// OverdueOrders = active orders where at least one installment is past due_date.
	// We track this separately because it's the metric a merchant cares most about.
	OverdueOrders   int `json:"overdue_orders"`
	TotalSalesCents int `json:"total_sales_cents"`
}

// Transaction is an order enriched with customer info, for the dashboard list view.
// MerchantID is excluded from JSON responses (it's redundant — the merchant is
// already authenticated) but kept in the struct for Elasticsearch indexing.
type Transaction struct {
	ID              uuid.UUID `json:"id"`
	MerchantID      uuid.UUID `json:"-"`
	CustomerName    string    `json:"customer_name"`
	CustomerEmail   string    `json:"customer_email"`
	TotalCents      int       `json:"total_cents"`
	Status          string    `json:"status"`
	NumInstallments int       `json:"num_installments"`
	CreatedAt       time.Time `json:"created_at"`
}

// TransactionDetail is a Transaction plus its installments, for the detail page.
// Embedding Transaction means all Transaction fields appear at the top level in JSON.
type TransactionDetail struct {
	Transaction
	Installments []Installment `json:"installments"`
}

// Installment mirrors the public.installments table.
type Installment struct {
	ID             uuid.UUID  `json:"id"`
	InstallmentNum int        `json:"installment_num"`
	AmountCents    int        `json:"amount_cents"`
	DueDate        time.Time  `json:"due_date"`
	Status         string     `json:"status"`
	PaidAt         *time.Time `json:"paid_at,omitempty"`
}
