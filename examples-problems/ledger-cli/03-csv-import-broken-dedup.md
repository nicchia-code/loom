# Broken CSV Import Deduplication

- **App**: `examples/ledger-cli`
- **Type**: Functional bug
- **Files**: `internal/importer/csv.go`

## Symptom
1. Two legitimate transactions on the same day with the same description but different amounts (e.g. two `Morning Coffee` rows on `2026-03-01` in `testdata/sample.csv` for `$4.50` and `$6.25`) have the second one silently dropped.
2. Re-importing the exact same CSV file a second time duplicates every imported transaction in the ledger.

## Root Cause
`ImportCSV` builds `seenInFile` using only `date|description` (ignoring amount) and never checks against transactions already present in `storage.Load()`.

## Reproduction
```sh
cd examples/ledger-cli
rm -f /tmp/ledger-dedup.json
LEDGER_FILE=/tmp/ledger-dedup.json go run . import testdata/sample.csv
# Only 5 of 6 rows imported (second Morning Coffee dropped)
LEDGER_FILE=/tmp/ledger-dedup.json go run . import testdata/sample.csv
# Now 10 rows in store (entire file duplicated)
```
