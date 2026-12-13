# Broken Severity Sorting and Case-Sensitive Search

- **App**: `examples/pulse-web`
- **Type**: Functional bug
- **Files**: `src/handlers/incidents.ts` (`handleListIncidents`)

## Symptom
1. `GET /api/incidents?sort=severity` orders incidents alphabetically (`critical`, `high`, `low`, `medium`), ranking `low` ahead of `medium`.
2. `GET /api/incidents?q=api` misses `"Elevated API latency in eu-west"` because the filter is case-sensitive.

## Root Cause
- Severity sorting uses `a.severity.localeCompare(b.severity)` instead of a numeric severity rank map.
- Search uses `String.prototype.includes` without normalizing case.
