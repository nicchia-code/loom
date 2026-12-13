# Fat HTTP Handlers Directly Coupled to File Storage

- **App**: `examples/pulse-web`
- **Type**: Architectural flaw
- **Files**: `src/handlers/incidents.ts`, `src/handlers/metrics.ts`, `src/store/jsonStore.ts`

## Symptom
Domain logic (SLA deadline calculation, ID generation, audit log creation, status/severity rules) is embedded directly inside HTTP route handlers and tightly coupled to `jsonStore`'s raw file format.

## Root Cause
There is no domain service or repository abstraction between the HTTP layer (`src/handlers/*`) and the JSON file persistence layer (`src/store/jsonStore.ts`). Changing persistence or reusing incident operations outside HTTP requires duplicating handler logic.
