# Date Range Filter Off-by-One

- **App**: `examples/ledger-cli`
- **Type**: Functional bug
- **Files**: `internal/report/monthly.go` (`FilterByDateRange`)

## Symptom
Running `list` or `report` with `--from 2026-03-01 --to 2026-03-31` silently drops transactions occurring on `2026-03-01` and `2026-03-31`.

## Root Cause
`FilterByDateRange` checks `!t.Date.After(from)` and `!t.Date.Before(to)`, which strictly excludes both boundary dates instead of treating `[from, to]` as an inclusive range.

## Reproduction
```sh
cd examples/ledger-cli
LEDGER_FILE=/tmp/ledger-test.json go run . import testdata/sample.csv
LEDGER_FILE=/tmp/ledger-test.json go run . list --from 2026-03-01 --to 2026-03-31
```
Notice `2026-03-01` (Morning Coffee) and `2026-03-31` (Grocery Store) are missing from the output.
