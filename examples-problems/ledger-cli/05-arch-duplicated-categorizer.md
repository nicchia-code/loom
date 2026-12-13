# Duplicated and Divergent Categorization Rules

- **App**: `examples/ledger-cli`
- **Type**: Architectural flaw
- **Files**: `internal/categorizer/rules.go`, `internal/importer/csv.go`

## Symptom
Adding a transaction via `ledger-cli add` categorizes `"Uber Airport Ride"` as `transport` and `"AWS Cloud Hosting"` as `cloud`, whereas importing the exact same descriptions via `ledger-cli import` categorizes `"Uber Airport Ride"` as `travel` and `"AWS Cloud Hosting"` as `uncategorized`.

## Root Cause
`internal/importer/csv.go` defines its own private `guessCategory` function instead of calling `internal/categorizer.Categorize`, and the two rule sets have drifted apart.
