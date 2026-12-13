package report

import (
	"testing"
	"time"

	"ledger-cli/internal/model"
)

func TestBuildSummaryBasic(t *testing.T) {
	txns := []model.Transaction{
		{ID: "1", Date: time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC), Description: "Coffee", Amount: 5.00, Currency: "USD", Category: "food"},
		{ID: "2", Date: time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC), Description: "Metro", Amount: 3.00, Currency: "USD", Category: "transport"},
	}
	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)
	filtered := FilterByDateRange(txns, from, to)
	if len(filtered) != 2 {
		t.Fatalf("expected 2 filtered txns, got %d", len(filtered))
	}
	sum, err := BuildSummary(filtered, nil, "USD")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sum.GrandTotal != 8.00 {
		t.Fatalf("expected 8.00, got %v", sum.GrandTotal)
	}
}
