package export

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"ledger-cli/internal/model"
)

func WriteFile(path, format string, txns []model.Transaction) error {
	switch strings.ToLower(format) {
	case "json":
		raw, err := json.MarshalIndent(txns, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(path, raw, 0o644)
	case "csv":
		// Manually joins fields without CSV quoting/escaping.
		var sb strings.Builder
		sb.WriteString("id,date,description,amount,currency,category\n")
		for _, t := range txns {
			sb.WriteString(fmt.Sprintf("%s,%s,%s,%.2f,%s,%s\n",
				t.ID,
				t.Date.Format("2006-01-02"),
				t.Description,
				t.Amount,
				t.Currency,
				t.Category,
			))
		}
		return os.WriteFile(path, []byte(sb.String()), 0o644)
	default:
		return fmt.Errorf("unsupported export format: %s", format)
	}
}
