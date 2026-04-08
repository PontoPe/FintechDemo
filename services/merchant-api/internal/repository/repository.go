package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pedro/fintech/services/merchant-api/internal/model"
)

// ErrNotFound is returned when a query finds no rows.
var ErrNotFound = pgx.ErrNoRows

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// GetMerchantByEmail reads from public.merchants — the table owned by the BNPL engine.
// The merchant API has READ-ONLY access here. It uses this table purely for login:
// look up the merchant by email, check the bcrypt hash, issue a JWT.
// We never INSERT or UPDATE this table from the merchant API.
func (r *Repository) GetMerchantByEmail(ctx context.Context, email string) (model.Merchant, error) {
	var m model.Merchant
	err := r.pool.QueryRow(ctx,
		`SELECT id, name, email, password, created_at FROM merchants WHERE email = $1`,
		email,
	).Scan(&m.ID, &m.Name, &m.Email, &m.PasswordHash, &m.CreatedAt)
	if err != nil {
		return m, fmt.Errorf("get merchant by email: %w", err)
	}
	return m, nil
}

// GetDashboardStats aggregates order data for a specific merchant.
//
// SQL aggregation is the right tool here — not Elasticsearch.
// Postgres can compute COUNT(*) FILTER (WHERE ...) in a single table scan.
// Elasticsearch aggregations exist but are better suited for approximate analytics
// at massive scale, not for precise financial counts like this.
//
// COALESCE(SUM(total_cents), 0): if the merchant has no orders, SUM returns NULL.
// COALESCE turns that NULL into 0 so we always return a number.
func (r *Repository) GetDashboardStats(ctx context.Context, merchantID uuid.UUID) (model.DashboardStats, error) {
	var stats model.DashboardStats
	err := r.pool.QueryRow(ctx, `
		SELECT
			COUNT(*)                                       AS total_orders,
			COUNT(*) FILTER (WHERE status = 'active')     AS active_orders,
			COUNT(*) FILTER (WHERE status = 'completed')  AS completed_orders,
			COALESCE(SUM(total_cents), 0)                 AS total_sales_cents
		FROM orders
		WHERE merchant_id = $1
	`, merchantID).Scan(
		&stats.TotalOrders,
		&stats.ActiveOrders,
		&stats.CompletedOrders,
		&stats.TotalSalesCents,
	)
	if err != nil {
		return stats, fmt.Errorf("get stats: %w", err)
	}

	// Overdue = active orders with at least one past-due pending installment.
	// DISTINCT prevents double-counting orders with multiple overdue installments.
	// This is a second query because it needs a JOIN, which can't be combined
	// cleanly with the aggregation above without a subquery.
	err = r.pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT o.id)
		FROM orders o
		JOIN installments i ON i.order_id = o.id
		WHERE o.merchant_id = $1
		  AND o.status = 'active'
		  AND i.status = 'pending'
		  AND i.due_date < CURRENT_DATE
	`, merchantID).Scan(&stats.OverdueOrders)
	if err != nil {
		return stats, fmt.Errorf("get overdue count: %w", err)
	}

	return stats, nil
}

// GetTransactions returns a paginated list of orders with customer info.
// This is the default path when no search query is provided — direct Postgres read.
//
// JOIN customers: we denormalize here at query time (not in storage) to give the
// frontend customer_name in a single request instead of two separate calls.
func (r *Repository) GetTransactions(ctx context.Context, merchantID uuid.UUID, limit, offset int) ([]model.Transaction, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT o.id, o.merchant_id, c.name, c.email, o.total_cents, o.status, o.num_installments, o.created_at
		FROM orders o
		JOIN customers c ON c.id = o.customer_id
		WHERE o.merchant_id = $1
		ORDER BY o.created_at DESC
		LIMIT $2 OFFSET $3
	`, merchantID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query transactions: %w", err)
	}
	defer rows.Close()

	var txs []model.Transaction
	for rows.Next() {
		var t model.Transaction
		if err := rows.Scan(
			&t.ID, &t.MerchantID, &t.CustomerName, &t.CustomerEmail,
			&t.TotalCents, &t.Status, &t.NumInstallments, &t.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		txs = append(txs, t)
	}
	return txs, rows.Err()
}

// GetAllTransactions returns every order for every merchant, used for the
// initial Elasticsearch sync at startup. No pagination — we load all of them.
func (r *Repository) GetAllTransactions(ctx context.Context) ([]model.Transaction, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT o.id, o.merchant_id, c.name, c.email, o.total_cents, o.status, o.num_installments, o.created_at
		FROM orders o
		JOIN customers c ON c.id = o.customer_id
		ORDER BY o.created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("query all transactions: %w", err)
	}
	defer rows.Close()

	var txs []model.Transaction
	for rows.Next() {
		var t model.Transaction
		if err := rows.Scan(
			&t.ID, &t.MerchantID, &t.CustomerName, &t.CustomerEmail,
			&t.TotalCents, &t.Status, &t.NumInstallments, &t.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		txs = append(txs, t)
	}
	return txs, rows.Err()
}

// GetTransactionDetail returns a single order with its installments.
// The merchantID check is critical for authorization: it ensures a merchant
// can't see another merchant's orders by guessing an order UUID.
// Even if the order exists, if it doesn't belong to this merchant, it returns nothing.
func (r *Repository) GetTransactionDetail(ctx context.Context, orderID, merchantID uuid.UUID) (model.TransactionDetail, error) {
	var detail model.TransactionDetail

	err := r.pool.QueryRow(ctx, `
		SELECT o.id, o.merchant_id, c.name, c.email, o.total_cents, o.status, o.num_installments, o.created_at
		FROM orders o
		JOIN customers c ON c.id = o.customer_id
		WHERE o.id = $1 AND o.merchant_id = $2
	`, orderID, merchantID).Scan(
		&detail.ID, &detail.MerchantID, &detail.CustomerName, &detail.CustomerEmail,
		&detail.TotalCents, &detail.Status, &detail.NumInstallments, &detail.CreatedAt,
	)
	if err != nil {
		return detail, fmt.Errorf("get transaction detail: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, installment_num, amount_cents, due_date, status, paid_at
		FROM installments
		WHERE order_id = $1
		ORDER BY installment_num
	`, orderID)
	if err != nil {
		return detail, fmt.Errorf("query installments: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var inst model.Installment
		if err := rows.Scan(
			&inst.ID, &inst.InstallmentNum, &inst.AmountCents,
			&inst.DueDate, &inst.Status, &inst.PaidAt,
		); err != nil {
			return detail, fmt.Errorf("scan installment: %w", err)
		}
		detail.Installments = append(detail.Installments, inst)
	}
	if err := rows.Err(); err != nil {
		return detail, err
	}

	return detail, nil
}
