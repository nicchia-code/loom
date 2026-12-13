# Currency Truncation and Floating-Point Money Arithmetic

- **App**: `examples/ledger-cli`
- **Type**: Functional bug
- **Files**: `internal/currency/converter.go`, `internal/model/transaction.go`, `internal/report/monthly.go`

## Symptom
Converted amounts consistently lose cents because `Convert` truncates toward zero (`math.Trunc(converted*100) / 100`) instead of rounding, and totals accumulate raw `float64` values across transactions.

## Root Cause
1. Money is stored and summed as `float64` instead of integer minor units (cents).
2. `currency.Convert` uses `math.Trunc` instead of `math.Round`, systematically under-reporting converted expenses (e.g. `34.99 EUR * 1.087 = 38.03413` → `38.03`, `28.40 EUR * 1.087 = 30.8708` → `30.87`, and `0.999` → `0.99`).

## Reproduction
Import `testdata/sample.csv` and run `report --currency USD`, or convert `10 EUR` to `GBP` (`10 * 1.087 / 1.265 = 8.59288` vs `100 EUR` to `GBP` = `85.9288` → truncated to `85.92` instead of `85.93`).
