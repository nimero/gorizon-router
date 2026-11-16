package budget_test

import (
	"testing"
	"time"

	"gorizon-router/internal/budget"
	"gorizon-router/internal/domain"
)

func TestAddAndUsed(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	ledger := budget.New(func() time.Time { return now })
	ledger.Sync([]domain.ClientKey{
		{ID: 1, BudgetLimit: 10, BudgetUsed: 1, ResetPeriod: domain.ResetNever, BudgetWindowStart: now},
	})

	if got := ledger.Used(1); got != 1 {
		t.Fatalf("Used = %v, want the stored 1", got)
	}
	ledger.Add(1, 2.5)
	ledger.Add(1, -100)
	if got := ledger.Used(1); got != 3.5 {
		t.Errorf("Used after charges = %v, want 3.5", got)
	}
}

func TestSyncPreservesLiveSpend(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	ledger := budget.New(func() time.Time { return now })
	ledger.Sync([]domain.ClientKey{{ID: 1, BudgetUsed: 1, ResetPeriod: domain.ResetNever, BudgetWindowStart: now}})
	ledger.Add(1, 2)

	ledger.Sync([]domain.ClientKey{{ID: 1, BudgetUsed: 1, ResetPeriod: domain.ResetNever, BudgetWindowStart: now}})
	if got := ledger.Used(1); got != 3 {
		t.Errorf("Used after reload = %v, want the live 3", got)
	}

	ledger.Sync(nil)
	if got := ledger.Used(1); got != 0 {
		t.Errorf("Used after the key was deleted = %v, want 0", got)
	}
}

func TestDailyAndMonthlyWindowsReset(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	ledger := budget.New(func() time.Time { return now })
	ledger.Sync([]domain.ClientKey{
		{ID: 1, BudgetUsed: 5, ResetPeriod: domain.ResetDaily, BudgetWindowStart: now.Add(-24 * time.Hour)},
		{ID: 2, BudgetUsed: 5, ResetPeriod: domain.ResetMonthly, BudgetWindowStart: now.Add(-31 * 24 * time.Hour)},
	})
	if got := ledger.Used(1); got != 0 {
		t.Errorf("daily window used = %v, want 0 on a new day", got)
	}
	if got := ledger.Used(2); got != 0 {
		t.Errorf("monthly window used = %v, want 0 in a new month", got)
	}
}
