# Divergent Validation Rules and Metric Definitions

- **App**: `examples/pulse-web`
- **Type**: Architectural flaw
- **Files**: `public/index.html`, `public/app.js`, `src/handlers/incidents.ts`, `src/handlers/metrics.ts`

## Symptom
1. The UI offers `"urgent"` as a severity option and enforces a minimum title length of 5 characters, while the backend enforces a minimum title length of 3 characters and rejects `"urgent"` with `400 Bad Request`.
2. `src/handlers/metrics.ts` counts `"mitigated"` incidents as still open and SLA-breached, duplicating status semantics independently from the rest of the app.

## Root Cause
Validation schemas and domain status definitions are not shared from a single source of truth; UI, incident handlers, and metrics handlers each hardcode their own rules.
