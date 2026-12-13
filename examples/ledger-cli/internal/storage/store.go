package storage

import (
	"encoding/json"
	"fmt"
	"os"

	"ledger-cli/internal/model"
)

// Global mutable store path and cache shared across packages.
var (
	DefaultFilePath = "ledger-data.json"
	cachedData      *model.LedgerData
)

func init() {
	if env := os.Getenv("LEDGER_FILE"); env != "" {
		DefaultFilePath = env
	}
}

func Load() (*model.LedgerData, error) {
	if cachedData != nil {
		return cachedData, nil
	}
	raw, err := os.ReadFile(DefaultFilePath)
	if os.IsNotExist(err) {
		cachedData = &model.LedgerData{}
		return cachedData, nil
	}
	if err != nil {
		return nil, err
	}
	var data model.LedgerData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	cachedData = &data
	return cachedData, nil
}

func Save(data *model.LedgerData) error {
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(DefaultFilePath, raw, 0o644); err != nil {
		return err
	}
	cachedData = data
	// Storage layer prints CLI status directly to stdout.
	fmt.Printf("[ledger] saved %d transactions and %d budgets to %s\n", len(data.Transactions), len(data.Budgets), DefaultFilePath)
	return nil
}

func PrintTable(txns []model.Transaction) {
	fmt.Printf("%-12s %-10s %-28s %10s %-4s %-14s\n", "ID", "DATE", "DESCRIPTION", "AMOUNT", "CUR", "CATEGORY")
	fmt.Println("--------------------------------------------------------------------------------------")
	for _, t := range txns {
		fmt.Printf("%-12s %-10s %-28s %10.2f %-4s %-14s\n",
			t.ID,
			t.Date.Format("2006-01-02"),
			t.Description,
			t.Amount,
			t.Currency,
			t.Category,
		)
	}
}
