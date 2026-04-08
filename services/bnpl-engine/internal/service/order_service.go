package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/pedro/fintech/services/bnpl-engine/internal/model"
	"github.com/pedro/fintech/services/bnpl-engine/internal/repository"
)

type OrderService struct {
	repo *repository.Repository
}

func NewOrderService(repo *repository.Repository) *OrderService {
	return &OrderService{repo: repo}
}

func (s *OrderService) CreateOrder(ctx context.Context, req model.CreateOrderRequest) (model.OrderWithInstallments, error) {
	if req.NumInstallments == 0 {
		req.NumInstallments = 4
	}

	amounts, err := SplitPayment(req.TotalCents, req.NumInstallments)
	if err != nil {
		return model.OrderWithInstallments{}, fmt.Errorf("split payment: %w", err)
	}

	now := time.Now().UTC()
	order := model.Order{
		ID:              uuid.New(),
		MerchantID:      req.MerchantID,
		CustomerID:      req.CustomerID,
		TotalCents:      req.TotalCents,
		Currency:        "USD",
		Status:          model.OrderStatusActive,
		NumInstallments: req.NumInstallments,
		CreatedAt:       now,
	}

	installments := BuildInstallments(order.ID, amounts, now)

	if err := s.repo.CreateOrderWithInstallments(ctx, order, installments); err != nil {
		return model.OrderWithInstallments{}, fmt.Errorf("create order: %w", err)
	}

	return model.OrderWithInstallments{
		Order:        order,
		Installments: installments,
	}, nil
}

func (s *OrderService) GetOrder(ctx context.Context, orderID uuid.UUID) (model.OrderWithInstallments, error) {
	order, err := s.repo.GetOrder(ctx, orderID)
	if err != nil {
		return model.OrderWithInstallments{}, err
	}

	installments, err := s.repo.GetInstallmentsByOrderID(ctx, orderID)
	if err != nil {
		return model.OrderWithInstallments{}, err
	}

	return model.OrderWithInstallments{
		Order:        order,
		Installments: installments,
	}, nil
}

func (s *OrderService) PayInstallment(ctx context.Context, installmentID uuid.UUID, amountCents int) (model.Installment, model.Order, error) {
	inst, err := s.repo.GetInstallment(ctx, installmentID)
	if err != nil {
		return model.Installment{}, model.Order{}, err
	}

	if err := ValidateInstallmentPayment(inst, amountCents); err != nil {
		return model.Installment{}, model.Order{}, err
	}

	return s.repo.PayInstallment(ctx, installmentID, time.Now().UTC())
}

func (s *OrderService) GetOrdersByMerchant(ctx context.Context, merchantID uuid.UUID, limit, offset int) ([]model.Order, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return s.repo.GetOrdersByMerchantID(ctx, merchantID, limit, offset)
}

func (s *OrderService) GetInstallments(ctx context.Context, orderID uuid.UUID) ([]model.Installment, error) {
	return s.repo.GetInstallmentsByOrderID(ctx, orderID)
}
