# Auth Bypass Header and Unprotected DELETE Endpoint

- **App**: `examples/pulse-web`
- **Type**: Functional / Security bug
- **Files**: `src/auth/session.ts`, `src/handlers/incidents.ts`

## Symptom
1. Any unauthenticated client can send `x-admin-override: true` to obtain an `admin` session on any protected endpoint (`POST /api/incidents`, `PATCH /api/incidents/:id`, `GET /api/me`).
2. `DELETE /api/incidents/:id` does not check authentication or roles at all, allowing anonymous deletion of any incident.

## Root Cause
- `getSession` in `src/auth/session.ts` blindly trusts the client-supplied `x-admin-override` HTTP header.
- `handleDeleteIncident` in `src/handlers/incidents.ts` never calls `getSession(req)`.

## Reproduction
```sh
curl -X DELETE http://localhost:3100/api/incidents/inc-1001
curl -H "x-admin-override: true" http://localhost:3100/api/me
```
