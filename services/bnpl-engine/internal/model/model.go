package model

import (
	"time"

	"github.com/google/uuid"
)

type OrderStatus string

const (
	OrderStatusActive    OrderStatus = "active"
	OrderStatusCompleted OrderStatus = "completed"
	OrderStatusDefaulted OrderStatus = "defaulted"
	OrderStatusCancelled OrderStatus = "cancelled"
)

type InstallmentStatus string

const (
	InstallmentStatusPending   InstallmentStatus = "pending"
	InstallmentStatusPaid      InstallmentStatus = "paid"
	InstallmentStatusOverdue   InstallmentStatus = "overdue"
	InstallmentStatusCancelled InstallmentStatus = "cancelled"
)

type Merchant struct {
	ID        uuid.UUID `json:"id" db:"id"`
	Name      string    `json:"name" db:"name"`
	Email     string    `json:"email" db:"email"`
	Password  string    `json:"-" db:"password"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

type Customer struct {
	ID        uuid.UUID `json:"id" db:"id"`
	Name      string    `json:"name" db:"name"`
	Email     string    `json:"email" db:"email"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

type Order struct {
	ID              uuid.UUID   `json:"id" db:"id"`
	MerchantID      uuid.UUID   `json:"merchant_id" db:"merchant_id"`
	CustomerID      uuid.UUID   `json:"customer_id" db:"customer_id"`
	TotalCents      int         `json:"total_cents" db:"total_cents"`
	Currency        string      `json:"currency" db:"currency"`
	Status          OrderStatus `json:"status" db:"status"`
	NumInstallments int         `json:"num_installments" db:"num_installments"`
	CreatedAt       time.Time   `json:"created_at" db:"created_at"`
}

type Installment struct {
	ID             uuid.UUID         `json:"id" db:"id"`
	OrderID        uuid.UUID         `json:"order_id" db:"order_id"`
	InstallmentNum int               `json:"installment_num" db:"installment_num"`
	AmountCents    int               `json:"amount_cents" db:"amount_cents"`
	DueDate        time.Time         `json:"due_date" db:"due_date"`
	Status         InstallmentStatus `json:"status" db:"status"`
	PaidAt         *time.Time        `json:"paid_at,omitempty" db:"paid_at"`
	CreatedAt      time.Time         `json:"created_at" db:"created_at"`
}

// OrderWithInstallments is the full order response including its installments.
type OrderWithInstallments struct {
	Order        Order         `json:"order"`
	Installments []Installment `json:"installments"`
}

// CreateOrderRequest is the input for creating a new BNPL order.
type CreateOrderRequest struct {
	MerchantID      uuid.UUID `json:"merchant_id"`
	CustomerID      uuid.UUID `json:"customer_id"`
	TotalCents      int       `json:"total_cents"`
	NumInstallments int       `json:"num_installments,omitempty"`
}

// PayInstallmentRequest is the input for making a payment.
type PayInstallmentRequest struct {
	AmountCents int `json:"amount_cents"`
}
