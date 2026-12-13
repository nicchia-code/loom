# ledger-cli

A personal and small-team expense ledger CLI written in Go.

## Usage

```sh
go run . add --date 2026-03-10 --desc "Coffee Shop" --amount 4.50 --currency USD
go run . import testdata/sample.csv
go run . list --from 2026-03-01 --to 2026-03-31
go run . report --from 2026-03-01 --to 2026-03-31 --currency USD
go run . budget --category food --limit 200
go run . export --format csv --out /tmp/out.csv
```

Data is stored by default in `ledger-data.json` (override with `LEDGER_FILE` env var).
