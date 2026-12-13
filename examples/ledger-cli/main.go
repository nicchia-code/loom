package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"ledger-cli/internal/categorizer"
	"ledger-cli/internal/export"
	"ledger-cli/internal/importer"
	"ledger-cli/internal/model"
	"ledger-cli/internal/report"
	"ledger-cli/internal/storage"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "add":
		err = runAdd(args)
	case "import":
		err = runImport(args)
	case "list":
		err = runList(args)
	case "report":
		err = runReport(args)
	case "budget":
		err = runBudget(args)
	case "export":
		err = runExport(args)
	default:
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Usage: ledger-cli <add|import|list|report|budget|export> [flags]")
}

func parseDateFlag(val string) (time.Time, error) {
	if strings.TrimSpace(val) == "" {
		return time.Time{}, nil
	}
	return time.Parse("2006-01-02", val)
}

func runAdd(args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	dateStr := fs.String("date", time.Now().Format("2006-01-02"), "date YYYY-MM-DD")
	desc := fs.String("desc", "", "description")
	amount := fs.Float64("amount", 0, "amount")
	cur := fs.String("currency", "USD", "currency")
	cat := fs.String("category", "", "category (optional)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *desc == "" {
		return fmt.Errorf("--desc is required")
	}
	dt, err := parseDateFlag(*dateStr)
	if err != nil {
		return err
	}
	data, err := storage.Load()
	if err != nil {
		return err
	}
	category := *cat
	if category == "" {
		category = categorizer.Categorize(*desc)
	}
	tx := model.Transaction{
		ID:          fmt.Sprintf("tx-%d", len(data.Transactions)+1),
		Date:        dt,
		Description: *desc,
		Amount:      *amount,
		Currency:    strings.ToUpper(*cur),
		Category:    category,
	}
	data.Transactions = append(data.Transactions, tx)
	return storage.Save(data)
}

func runImport(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ledger-cli import <file.csv>")
	}
	n, err := importer.ImportCSV(args[0])
	if err != nil {
		return err
	}
	fmt.Printf("Imported %d transactions\n", n)
	return nil
}

func runList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fromStr := fs.String("from", "", "start date YYYY-MM-DD")
	toStr := fs.String("to", "", "end date YYYY-MM-DD")
	if err := fs.Parse(args); err != nil {
		return err
	}
	from, err := parseDateFlag(*fromStr)
	if err != nil {
		return err
	}
	to, err := parseDateFlag(*toStr)
	if err != nil {
		return err
	}
	data, err := storage.Load()
	if err != nil {
		return err
	}
	filtered := report.FilterByDateRange(data.Transactions, from, to)
	storage.PrintTable(filtered)
	return nil
}

func runReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fromStr := fs.String("from", "", "start date YYYY-MM-DD")
	toStr := fs.String("to", "", "end date YYYY-MM-DD")
	cur := fs.String("currency", "USD", "target currency")
	if err := fs.Parse(args); err != nil {
		return err
	}
	from, err := parseDateFlag(*fromStr)
	if err != nil {
		return err
	}
	to, err := parseDateFlag(*toStr)
	if err != nil {
		return err
	}
	return report.PrintReport(from, to, *cur)
}

func runBudget(args []string) error {
	fs := flag.NewFlagSet("budget", flag.ContinueOnError)
	cat := fs.String("category", "", "category")
	limit := fs.Float64("limit", 0, "limit in USD")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *cat == "" {
		return fmt.Errorf("--category is required")
	}
	data, err := storage.Load()
	if err != nil {
		return err
	}
	updated := false
	for i := range data.Budgets {
		if strings.EqualFold(data.Budgets[i].Category, *cat) {
			data.Budgets[i].LimitUSD = *limit
			updated = true
		}
	}
	if !updated {
		data.Budgets = append(data.Budgets, model.Budget{Category: *cat, LimitUSD: *limit})
	}
	return storage.Save(data)
}

func runExport(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	format := fs.String("format", "json", "json or csv")
	out := fs.String("out", "", "output file path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return fmt.Errorf("--out is required")
	}
	data, err := storage.Load()
	if err != nil {
		return err
	}
	return export.WriteFile(*out, *format, data.Transactions)
}
