package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pedro/fintech/services/bnpl-engine/internal/model"
	"github.com/pedro/fintech/services/bnpl-engine/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTest(t *testing.T) (*Repository, context.Context) {
	pool := testutil.GetTestPool(t)
	testutil.CleanDB(t, pool)
	return New(pool), context.Background()
}

// createTestMerchantAndCustomer is a helper that inserts the FK rows needed
// for creating orders. Integration tests need real data in all referenced tables.
func createTestMerchantAndCustomer(t *testing.T, repo *Repository, ctx context.Context) (uuid.UUID, uuid.UUID) {
	t.Helper()
	merchantID := uuid.New()
	customerID := uuid.New()

	err := repo.CreateMerchant(ctx, model.Merchant{
		ID:        merchantID,
		Name:      "Test Merchant",
		Email:     merchantID.String() + "@test.com",
		Password:  "hashed_pw",
		CreatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)

	err = repo.CreateCustomer(ctx, model.Customer{
		ID:        customerID,
		Name:      "Test Customer",
		Email:     customerID.String() + "@test.com",
		CreatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)

	return merchantID, customerID
}

func TestCreateAndGetOrder(t *testing.T) {
	repo, ctx := setupTest(t)
	merchantID, customerID := createTestMerchantAndCustomer(t, repo, ctx)

	now := time.Now().UTC()
	order := model.Order{
		ID:              uuid.New(),
		MerchantID:      merchantID,
		CustomerID:      customerID,
		TotalCents:      10001,
		Currency:        "USD",
		Status:          model.OrderStatusActive,
		NumInstallments: 4,
		CreatedAt:       now,
	}

	installments := []model.Installment{
		{ID: uuid.New(), OrderID: order.ID, InstallmentNum: 1, AmountCents: 2501, DueDate: now.AddDate(0, 0, 14), Status: model.InstallmentStatusPending, CreatedAt: now},
		{ID: uuid.New(), OrderID: order.ID, InstallmentNum: 2, AmountCents: 2500, DueDate: now.AddDate(0, 0, 28), Status: model.InstallmentStatusPending, CreatedAt: now},
		{ID: uuid.New(), OrderID: order.ID, InstallmentNum: 3, AmountCents: 2500, DueDate: now.AddDate(0, 0, 42), Status: model.InstallmentStatusPending, CreatedAt: now},
		{ID: uuid.New(), OrderID: order.ID, InstallmentNum: 4, AmountCents: 2500, DueDate: now.AddDate(0, 0, 56), Status: model.InstallmentStatusPending, CreatedAt: now},
	}

	// Create
	err := repo.CreateOrderWithInstallments(ctx, order, installments)
	require.NoError(t, err)

	// Get order
	got, err := repo.GetOrder(ctx, order.ID)
	require.NoError(t, err)
	assert.Equal(t, order.ID, got.ID)
	assert.Equal(t, 10001, got.TotalCents)
	assert.Equal(t, model.OrderStatusActive, got.Status)

	// Get installments
	gotInsts, err := repo.GetInstallmentsByOrderID(ctx, order.ID)
	require.NoError(t, err)
	assert.Len(t, gotInsts, 4)
	assert.Equal(t, 2501, gotInsts[0].AmountCents)
	assert.Equal(t, 2500, gotInsts[1].AmountCents)
}

func TestPayInstallment_MarksOrderComplete(t *testing.T) {
	repo, ctx := setupTest(t)
	merchantID, customerID := createTestMerchantAndCustomer(t, repo, ctx)

	now := time.Now().UTC()
	order := model.Order{
		ID: uuid.New(), MerchantID: merchantID, CustomerID: customerID,
		TotalCents: 200, Currency: "USD", Status: model.OrderStatusActive,
		NumInstallments: 2, CreatedAt: now,
	}
	installments := []model.Installment{
		{ID: uuid.New(), OrderID: order.ID, InstallmentNum: 1, AmountCents: 100, DueDate: now.AddDate(0, 0, 14), Status: model.InstallmentStatusPending, CreatedAt: now},
		{ID: uuid.New(), OrderID: order.ID, InstallmentNum: 2, AmountCents: 100, DueDate: now.AddDate(0, 0, 28), Status: model.InstallmentStatusPending, CreatedAt: now},
	}
	require.NoError(t, repo.CreateOrderWithInstallments(ctx, order, installments))

	// Pay first installment — order should remain active
	inst1, order1, err := repo.PayInstallment(ctx, installments[0].ID, now)
	require.NoError(t, err)
	assert.Equal(t, model.InstallmentStatusPaid, inst1.Status)
	assert.Equal(t, model.OrderStatusActive, order1.Status)

	// Pay second installment — order should be completed
	inst2, order2, err := repo.PayInstallment(ctx, installments[1].ID, now)
	require.NoError(t, err)
	assert.Equal(t, model.InstallmentStatusPaid, inst2.Status)
	assert.Equal(t, model.OrderStatusCompleted, order2.Status)
}

func TestGetOrdersByMerchantID(t *testing.T) {
	repo, ctx := setupTest(t)
	merchantID, customerID := createTestMerchantAndCustomer(t, repo, ctx)

	now := time.Now().UTC()
	for i := 0; i < 3; i++ {
		order := model.Order{
			ID: uuid.New(), MerchantID: merchantID, CustomerID: customerID,
			TotalCents: 1000 * (i + 1), Currency: "USD", Status: model.OrderStatusActive,
			NumInstallments: 1, CreatedAt: now.Add(time.Duration(i) * time.Second),
		}
		installments := []model.Installment{
			{ID: uuid.New(), OrderID: order.ID, InstallmentNum: 1, AmountCents: order.TotalCents, DueDate: now.AddDate(0, 0, 14), Status: model.InstallmentStatusPending, CreatedAt: now},
		}
		require.NoError(t, repo.CreateOrderWithInstallments(ctx, order, installments))
	}

	orders, err := repo.GetOrdersByMerchantID(ctx, merchantID, 10, 0)
	require.NoError(t, err)
	assert.Len(t, orders, 3)

	// Should be ordered by created_at DESC
	assert.Equal(t, 3000, orders[0].TotalCents)
	assert.Equal(t, 2000, orders[1].TotalCents)
	assert.Equal(t, 1000, orders[2].TotalCents)
}

func TestGetOrder_NotFound(t *testing.T) {
	repo, ctx := setupTest(t)
	_, err := repo.GetOrder(ctx, uuid.New())
	assert.Error(t, err)
}
