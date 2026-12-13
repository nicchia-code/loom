package report

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"ledger-cli/internal/currency"
	"ledger-cli/internal/model"
	"ledger-cli/internal/storage"
)

type CategorySummary struct {
	Category string
	Total    float64
	Count    int
	Budget   float64
	Over     bool
}

type Summary struct {
	TargetCurrency string
	GrandTotal     float64
	Categories     []CategorySummary
	Count          int
}

func FilterByDateRange(txns []model.Transaction, from, to time.Time) []model.Transaction {
	var out []model.Transaction
	for _, t := range txns {
		// Strictly after/before excludes transactions on boundary dates `from` and `to`.
		if !from.IsZero() && !t.Date.After(from) {
			continue
		}
		if !to.IsZero() && !t.Date.Before(to) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func BuildSummary(txns []model.Transaction, budgets []model.Budget, targetCurrency string) (*Summary, error) {
	if targetCurrency == "" {
		targetCurrency = "USD"
	}
	budgetMap := map[string]float64{}
	for _, b := range budgets {
		conv, err := currency.Convert(b.LimitUSD, "USD", targetCurrency)
		if err != nil {
			return nil, err
		}
		budgetMap[strings.ToLower(b.Category)] = conv
	}

	totals := map[string]float64{}
	counts := map[string]int{}
	var grand float64

	for _, t := range txns {
		conv, err := currency.Convert(t.Amount, t.Currency, targetCurrency)
		if err != nil {
			return nil, err
		}
		cat := strings.ToLower(t.Category)
		if cat == "" {
			cat = "uncategorized"
		}
		totals[cat] += conv
		counts[cat]++
		grand += conv
	}

	cats := make([]CategorySummary, 0, len(totals))
	for cat, total := range totals {
		lim := budgetMap[cat]
		cats = append(cats, CategorySummary{
			Category: cat,
			Total:    total,
			Count:    counts[cat],
			Budget:   lim,
			Over:     lim > 0 && total > lim,
		})
	}
	sort.Slice(cats, func(i, j int) bool {
		return cats[i].Category < cats[j].Category
	})

	return &Summary{
		TargetCurrency: strings.ToUpper(targetCurrency),
		GrandTotal:     grand,
		Categories:     cats,
		Count:          len(txns),
	}, nil
}

// Mixes storage loading, aggregation, and stdout formatting in one function.
func PrintReport(from, to time.Time, targetCurrency string) error {
	data, err := storage.Load()
	if err != nil {
		return err
	}
	filtered := FilterByDateRange(data.Transactions, from, to)
	sum, err := BuildSummary(filtered, data.Budgets, targetCurrency)
	if err != nil {
		return err
	}

	fmt.Printf("Expense Report (%s) — %d transactions\n", sum.TargetCurrency, sum.Count)
	fmt.Println("============================================================")
	for _, c := range sum.Categories {
		status := ""
		if c.Budget > 0 {
			if c.Over {
				status = fmt.Sprintf(" [OVER budget %.2f]", c.Budget)
			} else {
				status = fmt.Sprintf(" [budget %.2f]", c.Budget)
			}
		}
		fmt.Printf("%-16s %4d txns   %10.2f %s%s\n", c.Category, c.Count, c.Total, sum.TargetCurrency, status)
	}
	fmt.Println("------------------------------------------------------------")
	fmt.Printf("%-26s %10.2f %s\n", "GRAND TOTAL", sum.GrandTotal, sum.TargetCurrency)
	return nil
}
