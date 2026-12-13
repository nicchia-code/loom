# CSV Export Does Not Escape Commas or Quotes

- **App**: `examples/ledger-cli`
- **Type**: Functional bug
- **Files**: `internal/export/json_csv.go`

## Symptom
Exporting transactions whose description contains a comma (such as `"Lunch, Client Meeting"` from `testdata/sample.csv`) produces a malformed CSV row with extra columns.

## Root Cause
`export.WriteFile` formats CSV lines manually with `fmt.Sprintf("%s,%s,%s,...")` instead of using `encoding/csv.Writer`.

## Reproduction
```sh
cd examples/ledger-cli
LEDGER_FILE=/tmp/ledger-exp.json go run . import testdata/sample.csv
LEDGER_FILE=/tmp/ledger-exp.json go run . export --format csv --out /tmp/out.csv
cat /tmp/out.csv
```
The row for `Lunch, Client Meeting` has 7 comma-separated fields instead of 6.
