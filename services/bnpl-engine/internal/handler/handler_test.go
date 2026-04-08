package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pedro/fintech/services/bnpl-engine/internal/model"
	"github.com/pedro/fintech/services/bnpl-engine/internal/repository"
	"github.com/pedro/fintech/services/bnpl-engine/internal/service"
	"github.com/pedro/fintech/services/bnpl-engine/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupHandler(t *testing.T) (*chi.Mux, uuid.UUID, uuid.UUID) {
	pool := testutil.GetTestPool(t)
	testutil.CleanDB(t, pool)

	repo := repository.New(pool)
	svc := service.NewOrderService(repo)
	h := New(svc)

	r := chi.NewRouter()
	h.RegisterRoutes(r)

	// Create a merchant and customer for tests.
	ctx := context.Background()
	merchantID := uuid.New()
	customerID := uuid.New()

	require.NoError(t, repo.CreateMerchant(ctx, model.Merchant{
		ID: merchantID, Name: "Test Merchant",
		Email: merchantID.String() + "@test.com", Password: "pw", CreatedAt: time.Now().UTC(),
	}))
	require.NoError(t, repo.CreateCustomer(ctx, model.Customer{
		ID: customerID, Name: "Jane Doe",
		Email: customerID.String() + "@test.com", CreatedAt: time.Now().UTC(),
	}))

	return r, merchantID, customerID
}

func TestCreateOrder_EndToEnd(t *testing.T) {
	r, merchantID, customerID := setupHandler(t)

	body, _ := json.Marshal(model.CreateOrderRequest{
		MerchantID:      merchantID,
		CustomerID:      customerID,
		TotalCents:      10001,
		NumInstallments: 4,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var result model.OrderWithInstallments
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))

	assert.Equal(t, 10001, result.Order.TotalCents)
	assert.Equal(t, model.OrderStatusActive, result.Order.Status)
	assert.Len(t, result.Installments, 4)

	// Verify the sum invariant holds through the entire stack.
	sum := 0
	for _, inst := range result.Installments {
		sum += inst.AmountCents
	}
	assert.Equal(t, 10001, sum)
	assert.Equal(t, 2501, result.Installments[0].AmountCents)
}

func TestPayInstallment_EndToEnd(t *testing.T) {
	r, merchantID, customerID := setupHandler(t)

	// Create an order.
	body, _ := json.Marshal(model.CreateOrderRequest{
		MerchantID: merchantID, CustomerID: customerID,
		TotalCents: 200, NumInstallments: 2,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	var created model.OrderWithInstallments
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))

	// Pay installment 1.
	payBody, _ := json.Marshal(model.PayInstallmentRequest{AmountCents: 100})
	payReq := httptest.NewRequest(http.MethodPost,
		"/api/v1/installments/"+created.Installments[0].ID.String()+"/pay",
		bytes.NewReader(payBody))
	payReq.Header.Set("Content-Type", "application/json")
	payW := httptest.NewRecorder()
	r.ServeHTTP(payW, payReq)

	assert.Equal(t, http.StatusOK, payW.Code)

	var payResult struct {
		Installment model.Installment `json:"installment"`
		Order       model.Order       `json:"order"`
	}
	require.NoError(t, json.Unmarshal(payW.Body.Bytes(), &payResult))
	assert.Equal(t, model.InstallmentStatusPaid, payResult.Installment.Status)
	assert.Equal(t, model.OrderStatusActive, payResult.Order.Status)

	// Pay installment 2 — order should complete.
	payBody2, _ := json.Marshal(model.PayInstallmentRequest{AmountCents: 100})
	payReq2 := httptest.NewRequest(http.MethodPost,
		"/api/v1/installments/"+created.Installments[1].ID.String()+"/pay",
		bytes.NewReader(payBody2))
	payReq2.Header.Set("Content-Type", "application/json")
	payW2 := httptest.NewRecorder()
	r.ServeHTTP(payW2, payReq2)

	assert.Equal(t, http.StatusOK, payW2.Code)

	var payResult2 struct {
		Installment model.Installment `json:"installment"`
		Order       model.Order       `json:"order"`
	}
	require.NoError(t, json.Unmarshal(payW2.Body.Bytes(), &payResult2))
	assert.Equal(t, model.InstallmentStatusPaid, payResult2.Installment.Status)
	assert.Equal(t, model.OrderStatusCompleted, payResult2.Order.Status)
}

func TestPayInstallment_WrongAmount(t *testing.T) {
	r, merchantID, customerID := setupHandler(t)

	body, _ := json.Marshal(model.CreateOrderRequest{
		MerchantID: merchantID, CustomerID: customerID,
		TotalCents: 1000, NumInstallments: 4,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var created model.OrderWithInstallments
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))

	// Try to pay wrong amount.
	payBody, _ := json.Marshal(model.PayInstallmentRequest{AmountCents: 999})
	payReq := httptest.NewRequest(http.MethodPost,
		"/api/v1/installments/"+created.Installments[0].ID.String()+"/pay",
		bytes.NewReader(payBody))
	payReq.Header.Set("Content-Type", "application/json")
	payW := httptest.NewRecorder()
	r.ServeHTTP(payW, payReq)

	assert.Equal(t, http.StatusBadRequest, payW.Code)
}

func TestPayInstallment_DoublePay(t *testing.T) {
	r, merchantID, customerID := setupHandler(t)

	body, _ := json.Marshal(model.CreateOrderRequest{
		MerchantID: merchantID, CustomerID: customerID,
		TotalCents: 500, NumInstallments: 1,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var created model.OrderWithInstallments
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))

	installmentID := created.Installments[0].ID.String()

	// First payment succeeds.
	payBody, _ := json.Marshal(model.PayInstallmentRequest{AmountCents: 500})
	payReq := httptest.NewRequest(http.MethodPost, "/api/v1/installments/"+installmentID+"/pay", bytes.NewReader(payBody))
	payReq.Header.Set("Content-Type", "application/json")
	payW := httptest.NewRecorder()
	r.ServeHTTP(payW, payReq)
	assert.Equal(t, http.StatusOK, payW.Code)

	// Second payment should fail — already paid.
	payBody2, _ := json.Marshal(model.PayInstallmentRequest{AmountCents: 500})
	payReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/installments/"+installmentID+"/pay", bytes.NewReader(payBody2))
	payReq2.Header.Set("Content-Type", "application/json")
	payW2 := httptest.NewRecorder()
	r.ServeHTTP(payW2, payReq2)
	assert.Equal(t, http.StatusBadRequest, payW2.Code)
}

func TestGetOrder_EndToEnd(t *testing.T) {
	r, merchantID, customerID := setupHandler(t)

	// Create an order first.
	body, _ := json.Marshal(model.CreateOrderRequest{
		MerchantID: merchantID, CustomerID: customerID,
		TotalCents: 5000, NumInstallments: 4,
	})
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	r.ServeHTTP(createW, createReq)

	var created model.OrderWithInstallments
	require.NoError(t, json.Unmarshal(createW.Body.Bytes(), &created))

	// GET the order back.
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/orders/"+created.Order.ID.String(), nil)
	getW := httptest.NewRecorder()
	r.ServeHTTP(getW, getReq)

	assert.Equal(t, http.StatusOK, getW.Code)

	var got model.OrderWithInstallments
	require.NoError(t, json.Unmarshal(getW.Body.Bytes(), &got))
	assert.Equal(t, created.Order.ID, got.Order.ID)
	assert.Len(t, got.Installments, 4)
}

func TestCreateOrder_BadRequest(t *testing.T) {
	r, _, _ := setupHandler(t)

	// Missing required fields.
	body, _ := json.Marshal(map[string]any{"total_cents": -5})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}
