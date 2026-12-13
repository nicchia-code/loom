# Global Mutable Storage State and CLI Coupling

- **App**: `examples/ledger-cli`
- **Type**: Architectural flaw
- **Files**: `internal/storage/store.go`, `internal/report/monthly.go`

## Symptom
- Storage and reporting cannot be tested cleanly in parallel or injected with an in-memory store.
- Calling `storage.Save` prints directly to `stdout`, polluting programmatic callers or piped output.
- `storage.PrintTable` puts CLI presentation logic inside the persistence package, and `report.PrintReport` mixes storage loading, aggregation, and `stdout` printing.

## Root Cause
`internal/storage` holds package-level mutable globals (`DefaultFilePath`, `cachedData`) and mixes file I/O with CLI formatting. Higher-level packages (`report`, `importer`, `main`) depend on these globals rather than an injected repository interface.
