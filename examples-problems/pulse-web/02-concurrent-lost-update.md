# Concurrent Lost Update on JSON File Store

- **App**: `examples/pulse-web`
- **Type**: Functional bug
- **Files**: `src/store/jsonStore.ts`, `src/handlers/incidents.ts`

## Symptom
When two or more `POST /api/incidents` or `PATCH /api/incidents/:id` requests arrive concurrently, one overwrites the other's changes and incidents disappear (or receive colliding IDs).

## Root Cause
`readState()` and `writeState()` perform unsynchronized read-modify-write cycles on the JSON file with no mutex/write queue, and `handleCreateIncident` / `handleUpdateIncident` have an async gap between read and write.

## Reproduction
Fire two concurrent `POST /api/incidents` requests with `Promise.all`; only one of the two newly created incidents survives in `pulse-data.json`.
