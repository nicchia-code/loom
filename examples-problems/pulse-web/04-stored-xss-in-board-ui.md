# Stored XSS in Incident Board UI

- **App**: `examples/pulse-web`
- **Type**: Functional / Security bug
- **Files**: `public/app.js` (`loadBoard`)

## Symptom
Creating an incident with HTML/JavaScript in `title` or `description` (e.g. `<img src=x onerror="alert(1)">`) executes arbitrary script in every user's browser when the board renders.

## Root Cause
`loadBoard` interpolates untrusted `inc.title` and `inc.description` directly into `list.innerHTML` without HTML escaping or DOM text node creation.
