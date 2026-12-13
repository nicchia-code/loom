package importer

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"ledger-cli/internal/model"
	"ledger-cli/internal/storage"
)

// Duplicated and slightly diverged from internal/categorizer/rules.go.
func guessCategory(desc string) string {
	d := strings.ToLower(desc)
	switch {
	case strings.Contains(d, "coffee"), strings.Contains(d, "cafe"), strings.Contains(d, "grocery"):
		return "food"
	case strings.Contains(d, "uber"), strings.Contains(d, "hotel"), strings.Contains(d, "flight"):
		return "travel"
	case strings.Contains(d, "metro"):
		return "transport"
	default:
		return "uncategorized"
	}
}

func ImportCSV(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return 0, err
	}
	if len(rows) <= 1 {
		return 0, nil
	}

	data, err := storage.Load()
	if err != nil {
		return 0, err
	}

	// Only tracks duplicates within this CSV by date+description (ignores amount and existing store data).
	seenInFile := map[string]bool{}
	added := 0
	for i, row := range rows[1:] {
		if len(row) < 4 {
			continue
		}
		dt, err := time.Parse("2006-01-02", strings.TrimSpace(row[0]))
		if err != nil {
			continue
		}
		desc := strings.TrimSpace(row[1])
		amt, err := strconv.ParseFloat(strings.TrimSpace(row[2]), 64)
		if err != nil {
			continue
		}
		cur := strings.TrimSpace(row[3])
		if cur == "" {
			cur = "USD"
		}

		dedupKey := dt.Format("2006-01-02") + "|" + strings.ToLower(desc)
		if seenInFile[dedupKey] {
			continue
		}
		seenInFile[dedupKey] = true

		cat := ""
		if len(row) >= 5 && strings.TrimSpace(row[4]) != "" {
			cat = strings.TrimSpace(row[4])
		} else {
			cat = guessCategory(desc)
		}

		tx := model.Transaction{
			ID:          fmt.Sprintf("csv-%d-%d", len(data.Transactions)+1, i+1),
			Date:        dt,
			Description: desc,
			Amount:      amt,
			Currency:    cur,
			Category:    cat,
		}
		data.Transactions = append(data.Transactions, tx)
		added++
	}

	if err := storage.Save(data); err != nil {
		return 0, err
	}
	return added, nil
}
