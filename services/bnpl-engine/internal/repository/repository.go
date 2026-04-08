package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pedro/fintech/services/bnpl-engine/internal/model"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// CreateOrderWithInstallments inserts the order and all its installments in a
// single transaction. If any insert fails, the whole thing rolls back.
// This is critical for financial data — you never want a half-created order.
func (r *Repository) CreateOrderWithInstallments(ctx context.Context, order model.Order, installments []model.Installment) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx,
		`INSERT INTO orders (id, merchant_id, customer_id, total_cents, currency, status, num_installments, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		order.ID, order.MerchantID, order.CustomerID, order.TotalCents,
		order.Currency, order.Status, order.NumInstallments, order.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}

	for _, inst := range installments {
		_, err = tx.Exec(ctx,
			`INSERT INTO installments (id, order_id, installment_num, amount_cents, due_date, status, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			inst.ID, inst.OrderID, inst.InstallmentNum, inst.AmountCents,
			inst.DueDate, inst.Status, inst.CreatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert installment %d: %w", inst.InstallmentNum, err)
		}
	}

	return tx.Commit(ctx)
}

func (r *Repository) GetOrder(ctx context.Context, id uuid.UUID) (model.Order, error) {
	var o model.Order
	err := r.pool.QueryRow(ctx,
		`SELECT id, merchant_id, customer_id, total_cents, currency, status, num_installments, created_at
		 FROM orders WHERE id = $1`, id,
	).Scan(&o.ID, &o.MerchantID, &o.CustomerID, &o.TotalCents, &o.Currency, &o.Status, &o.NumInstallments, &o.CreatedAt)
	if err != nil {
		return o, fmt.Errorf("get order: %w", err)
	}
	return o, nil
}

func (r *Repository) GetInstallmentsByOrderID(ctx context.Context, orderID uuid.UUID) ([]model.Installment, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, order_id, installment_num, amount_cents, due_date, status, paid_at, created_at
		 FROM installments WHERE order_id = $1 ORDER BY installment_num`, orderID,
	)
	if err != nil {
		return nil, fmt.Errorf("query installments: %w", err)
	}
	defer rows.Close()

	var installments []model.Installment
	for rows.Next() {
		var inst model.Installment
		err := rows.Scan(&inst.ID, &inst.OrderID, &inst.InstallmentNum, &inst.AmountCents,
			&inst.DueDate, &inst.Status, &inst.PaidAt, &inst.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("scan installment: %w", err)
		}
		installments = append(installments, inst)
	}
	return installments, rows.Err()
}

func (r *Repository) GetInstallment(ctx context.Context, id uuid.UUID) (model.Installment, error) {
	var inst model.Installment
	err := r.pool.QueryRow(ctx,
		`SELECT id, order_id, installment_num, amount_cents, due_date, status, paid_at, created_at
		 FROM installments WHERE id = $1`, id,
	).Scan(&inst.ID, &inst.OrderID, &inst.InstallmentNum, &inst.AmountCents,
		&inst.DueDate, &inst.Status, &inst.PaidAt, &inst.CreatedAt)
	if err != nil {
		return inst, fmt.Errorf("get installment: %w", err)
	}
	return inst, nil
}

// PayInstallment marks an installment as paid within a transaction, then checks
// if all installments are paid to update the order status to completed.
// Uses SELECT ... FOR UPDATE to prevent concurrent double-payments.
func (r *Repository) PayInstallment(ctx context.Context, installmentID uuid.UUID, paidAt time.Time) (model.Installment, model.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return model.Installment{}, model.Order{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	// Lock the installment row to prevent concurrent payments.
	var inst model.Installment
	err = tx.QueryRow(ctx,
		`SELECT id, order_id, installment_num, amount_cents, due_date, status, paid_at, created_at
		 FROM installments WHERE id = $1 FOR UPDATE`, installmentID,
	).Scan(&inst.ID, &inst.OrderID, &inst.InstallmentNum, &inst.AmountCents,
		&inst.DueDate, &inst.Status, &inst.PaidAt, &inst.CreatedAt)
	if err != nil {
		return model.Installment{}, model.Order{}, fmt.Errorf("lock installment: %w", err)
	}

	// Mark as paid.
	_, err = tx.Exec(ctx,
		`UPDATE installments SET status = 'paid', paid_at = $1 WHERE id = $2`,
		paidAt, installmentID,
	)
	if err != nil {
		return model.Installment{}, model.Order{}, fmt.Errorf("update installment: %w", err)
	}
	inst.Status = model.InstallmentStatusPaid
	inst.PaidAt = &paidAt

	// Check if all installments for this order are now paid.
	var unpaidCount int
	err = tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM installments WHERE order_id = $1 AND status != 'paid'`, inst.OrderID,
	).Scan(&unpaidCount)
	if err != nil {
		return model.Installment{}, model.Order{}, fmt.Errorf("count unpaid: %w", err)
	}

	// unpaidCount includes the one we just updated (the UPDATE hasn't been
	// "seen" by the COUNT in the same tx? Actually it has — Postgres sees
	// its own writes within a transaction). But we already set status='paid'
	// above, so the count should exclude it.

	orderStatus := model.OrderStatusActive
	if unpaidCount == 0 {
		orderStatus = model.OrderStatusCompleted
		_, err = tx.Exec(ctx,
			`UPDATE orders SET status = 'completed' WHERE id = $1`, inst.OrderID,
		)
		if err != nil {
			return model.Installment{}, model.Order{}, fmt.Errorf("complete order: %w", err)
		}
	}

	var order model.Order
	err = tx.QueryRow(ctx,
		`SELECT id, merchant_id, customer_id, total_cents, currency, status, num_installments, created_at
		 FROM orders WHERE id = $1`, inst.OrderID,
	).Scan(&order.ID, &order.MerchantID, &order.CustomerID, &order.TotalCents,
		&order.Currency, &order.Status, &order.NumInstallments, &order.CreatedAt)
	if err != nil {
		return model.Installment{}, model.Order{}, fmt.Errorf("get order: %w", err)
	}
	_ = orderStatus // status is read from DB after update

	if err := tx.Commit(ctx); err != nil {
		return model.Installment{}, model.Order{}, fmt.Errorf("commit: %w", err)
	}

	return inst, order, nil
}

func (r *Repository) GetOrdersByMerchantID(ctx context.Context, merchantID uuid.UUID, limit, offset int) ([]model.Order, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, merchant_id, customer_id, total_cents, currency, status, num_installments, created_at
		 FROM orders WHERE merchant_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
		merchantID, limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("query orders: %w", err)
	}
	defer rows.Close()

	var orders []model.Order
	for rows.Next() {
		var o model.Order
		err := rows.Scan(&o.ID, &o.MerchantID, &o.CustomerID, &o.TotalCents,
			&o.Currency, &o.Status, &o.NumInstallments, &o.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

// CreateMerchant inserts a new merchant.
func (r *Repository) CreateMerchant(ctx context.Context, m model.Merchant) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO merchants (id, name, email, password, created_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		m.ID, m.Name, m.Email, m.Password, m.CreatedAt,
	)
	return err
}

// CreateCustomer inserts a new customer.
func (r *Repository) CreateCustomer(ctx context.Context, c model.Customer) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO customers (id, name, email, created_at)
		 VALUES ($1, $2, $3, $4)`,
		c.ID, c.Name, c.Email, c.CreatedAt,
	)
	return err
}

// ErrNotFound is returned when a query returns no rows.
var ErrNotFound = pgx.ErrNoRows
