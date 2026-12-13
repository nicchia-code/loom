# Examples Problems Catalog

This directory sits **outside** `examples/` so that agents tested inside an example app do not accidentally read spoilers about the intentional bugs and architectural flaws.

None of the apps in `examples/` have `loom` initialized. Use them to evaluate `loom` workflows (for example: onboarding with `loom init` + `loom-bootstrap`, building flows with `loom-graph`, diagnosing cross-module bugs, or comparing agent performance with vs. without `loom`).

For the full A/B evaluation procedure, standardized prompts, and scoring rubric, see [EVALUATION_PROTOCOL.md](./EVALUATION_PROTOCOL.md).

## Apps

| App | Type | Size | Stack | Problems |
| --- | --- | --- | --- | --- |
| `examples/ledger-cli` | CLI | Medium (12 files) | Go (zero external deps) | 4 functional, 2 architectural — see `ledger-cli/` |
| `examples/pulse-web` | Web App | Medium (12 files) | Bun + TypeScript (zero deps) | 4 functional/security, 2 architectural — see `pulse-web/` |
| `examples/shopflow-web` | Web App | Large (24 files) | Bun + TypeScript (zero deps) | 6 functional, 3 architectural — see `shopflow-web/` |
