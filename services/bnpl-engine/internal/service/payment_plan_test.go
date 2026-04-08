package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pedro/fintech/services/bnpl-engine/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitPayment(t *testing.T) {
	tests := []struct {
		name            string
		totalCents      int
		numInstallments int
		want            []int
		wantErr         bool
	}{
		{
			name:            "even split: $100 into 4",
			totalCents:      10000,
			numInstallments: 4,
			want:            []int{2500, 2500, 2500, 2500},
		},
		{
			name:            "remainder of 1: $100.01 into 4",
			totalCents:      10001,
			numInstallments: 4,
			want:            []int{2501, 2500, 2500, 2500},
		},
		{
			name:            "remainder of 3: $100.03 into 4",
			totalCents:      10003,
			numInstallments: 4,
			want:            []int{2501, 2501, 2501, 2500},
		},
		{
			name:            "single installment",
			totalCents:      9999,
			numInstallments: 1,
			want:            []int{9999},
		},
		{
			name:            "two installments with odd cent",
			totalCents:      1,
			numInstallments: 1,
			want:            []int{1},
		},
		{
			name:            "minimum split: 3 cents into 3",
			totalCents:      3,
			numInstallments: 3,
			want:            []int{1, 1, 1},
		},
		{
			name:            "error: zero total",
			totalCents:      0,
			numInstallments: 4,
			wantErr:         true,
		},
		{
			name:            "error: negative total",
			totalCents:      -100,
			numInstallments: 4,
			wantErr:         true,
		},
		{
			name:            "error: zero installments",
			totalCents:      10000,
			numInstallments: 0,
			wantErr:         true,
		},
		{
			name:            "error: more installments than cents",
			totalCents:      3,
			numInstallments: 4,
			wantErr:         true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SplitPayment(tt.totalCents, tt.numInstallments)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)

			// THE critical invariant: sum must ALWAYS equal the original total.
			sum := 0
			for _, v := range got {
				sum += v
			}
			assert.Equal(t, tt.totalCents, sum, "sum of installments must equal total")

			// Every installment must be positive.
			for _, v := range got {
				assert.Greater(t, v, 0, "each installment must be positive")
			}
		})
	}
}

func TestSplitPayment_SumInvariant_Fuzz(t *testing.T) {
	// Test a wide range of amounts and installment counts to verify the sum
	// invariant holds universally. This is the kind of test that catches
	// off-by-one errors in financial math.
	for total := 1; total <= 1000; total++ {
		for n := 1; n <= total && n <= 12; n++ {
			amounts, err := SplitPayment(total, n)
			require.NoError(t, err, "total=%d n=%d", total, n)

			sum := 0
			for _, a := range amounts {
				sum += a
				assert.Greater(t, a, 0, "total=%d n=%d", total, n)
			}
			assert.Equal(t, total, sum, "total=%d n=%d", total, n)
			assert.Len(t, amounts, n, "total=%d n=%d", total, n)
		}
	}
}

func TestBuildInstallments(t *testing.T) {
	orderID := uuid.New()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	amounts := []int{2501, 2500, 2500, 2500}

	installments := BuildInstallments(orderID, amounts, start)

	assert.Len(t, installments, 4)

	for i, inst := range installments {
		assert.Equal(t, orderID, inst.OrderID)
		assert.Equal(t, i+1, inst.InstallmentNum)
		assert.Equal(t, amounts[i], inst.AmountCents)
		assert.Equal(t, model.InstallmentStatusPending, inst.Status)
		assert.Nil(t, inst.PaidAt)

		// Due dates should be 2 weeks apart.
		expectedDue := start.AddDate(0, 0, 14*(i+1))
		assert.Equal(t, expectedDue, inst.DueDate)
	}
}

func TestValidateInstallmentPayment(t *testing.T) {
	base := model.Installment{
		InstallmentNum: 1,
		AmountCents:    2500,
		Status:         model.InstallmentStatusPending,
	}

	t.Run("valid payment", func(t *testing.T) {
		err := ValidateInstallmentPayment(base, 2500)
		assert.NoError(t, err)
	})

	t.Run("overdue installment can still be paid", func(t *testing.T) {
		overdue := base
		overdue.Status = model.InstallmentStatusOverdue
		err := ValidateInstallmentPayment(overdue, 2500)
		assert.NoError(t, err)
	})

	t.Run("already paid", func(t *testing.T) {
		paid := base
		paid.Status = model.InstallmentStatusPaid
		err := ValidateInstallmentPayment(paid, 2500)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "already paid")
	})

	t.Run("cancelled", func(t *testing.T) {
		cancelled := base
		cancelled.Status = model.InstallmentStatusCancelled
		err := ValidateInstallmentPayment(cancelled, 2500)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "cancelled")
	})

	t.Run("wrong amount", func(t *testing.T) {
		err := ValidateInstallmentPayment(base, 1000)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "does not match")
	})
}
