package service

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/pedro/fintech/services/bnpl-engine/internal/model"
)

// SplitPayment divides totalCents into n installments, distributing any
// remainder cents across the first installments so the sum is always exact.
//
// Example: SplitPayment(10001, 4) → [2501, 2500, 2500, 2500]
// The first (10001 % 4 = 1) installments get +1 cent each.
func SplitPayment(totalCents, numInstallments int) ([]int, error) {
	if totalCents <= 0 {
		return nil, fmt.Errorf("total_cents must be positive, got %d", totalCents)
	}
	if numInstallments <= 0 {
		return nil, fmt.Errorf("num_installments must be positive, got %d", numInstallments)
	}
	if numInstallments > totalCents {
		return nil, fmt.Errorf("cannot split %d cents into %d installments (would create $0 installments)", totalCents, numInstallments)
	}

	base := totalCents / numInstallments
	remainder := totalCents % numInstallments

	amounts := make([]int, numInstallments)
	for i := range amounts {
		amounts[i] = base
		if i < remainder {
			amounts[i]++
		}
	}
	return amounts, nil
}

// BuildInstallments creates installment records from the split amounts.
// Installments are due every 2 weeks starting from now.
func BuildInstallments(orderID uuid.UUID, amounts []int, startDate time.Time) []model.Installment {
	installments := make([]model.Installment, len(amounts))
	for i, amount := range amounts {
		installments[i] = model.Installment{
			ID:             uuid.New(),
			OrderID:        orderID,
			InstallmentNum: i + 1,
			AmountCents:    amount,
			DueDate:        startDate.AddDate(0, 0, 14*(i+1)),
			Status:         model.InstallmentStatusPending,
			CreatedAt:      startDate,
		}
	}
	return installments
}

// ValidateInstallmentPayment checks if an installment can be paid.
func ValidateInstallmentPayment(inst model.Installment, amountCents int) error {
	if inst.Status == model.InstallmentStatusPaid {
		return fmt.Errorf("installment %d is already paid", inst.InstallmentNum)
	}
	if inst.Status == model.InstallmentStatusCancelled {
		return fmt.Errorf("installment %d is cancelled", inst.InstallmentNum)
	}
	if amountCents != inst.AmountCents {
		return fmt.Errorf("payment amount %d does not match installment amount %d", amountCents, inst.AmountCents)
	}
	return nil
}
