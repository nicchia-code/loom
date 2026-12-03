---
name: loom-graph
description: Use when the user runs `loom graph init` or asks to build, decompose, or refresh visual n8n-style flows in `.loom/flows/` for `loom graph`: inspects real code, splits the system into clean 4-9 step end-to-end flows with data I/O and semantic risks, and seals SHA-256 source hashes with `loom graph seal`.
---

# loom graph

Decompose a codebase into **clean, focused n8n-style end-to-end flows** stored in `.loom/flows/<id>.yaml` so humans can inspect data, logic, and semantic risks without a tangled "hairball" graph.

## 1. Inspect the project blueprint

```sh
loom graph init --json
loom graph status
```

Read the candidate entrypoints (HTTP routes, CLI commands, webhooks, cron jobs, UI actions) and the existing `.loom/nodes/` map. If flows already exist, focus on any flow marked `STALE` or `UNSEALED`.

## 2. Decompose into focused flows (never a hairball)

- Create **one file per end-to-end business flow**: `.loom/flows/<kebab-id>.yaml` (e.g. `create-link.yaml`, `user-signup.yaml`, `stripe-webhook.yaml`).
- Keep each flow to **4–9 steps** tracing the real execution path left-to-right:
  `trigger` -> `auth` / `validate` -> `logic` -> `db_read` / `db_write` / `external` -> `response` / `error`.
- **Read the actual source files** for every step so `file`, `lines` (e.g. `14-39`), `inputs`, and `outputs` reflect reality, not guesses.

## 3. Flow YAML schema

```yaml
id: create-link
title: Create Short Link
summary: Validates input, checks auth, and inserts link into database
trigger: POST /links
tags: [api, links]
steps:
  - id: entry
    kind: trigger          # trigger | auth | validate | logic | db_read | db_write | external | response | error
    label: POST /links
    node: links-api        # optional .loom/nodes/<id>
    file: src/routes/links.ts
    lines: 10-22
    summary: Parses request payload
    outputs: [body: CreateLinkInput]
    next:
      - to: check-auth
        branch: ok
  - id: check-auth
    kind: auth
    label: Verify Session
    file: src/auth/session.ts
    lines: 5-18
    outputs: [user: User]
    next:
      - to: save-link
        label: valid
        branch: ok
      - to: err-unauth
        label: missing token
        branch: error
  - id: save-link
    kind: db_write
    label: Insert Link
    node: links-db
    file: src/db/links.ts
    lines: 24-40
    inputs: [user.id, body.url]
    outputs: [link: Link]
    risks:
      - severity: warn     # error | warn | info
        message: No duplicate-slug conflict handling before insert
    next:
      - to: ok-resp
        branch: ok
  - id: ok-resp
    kind: response
    label: 201 Created
    inputs: [link]
  - id: err-unauth
    kind: error
    label: 401 Unauthorized
```

## 4. Identify genuine semantic risks

Attach `risks:` directly to the step where the risk lives:
- `error`: mutating DB write without auth/ownership check, SQL/command injection, secrets leaked in response, swallowed error in critical path.
- `warn`: missing input validation, unhandled external network timeout/error branch, unbounded query (`SELECT *` without limit), missing duplicate/conflict check.
- `info`: missing tests or missing `.loom/requirements/` coverage on a critical step.

## 5. Seal and verify

```sh
loom graph seal
loom graph status
```

`loom graph seal` validates every flow schema and locks the SHA-256 `source_hashes` of all referenced files. Whenever a source file changes later, `loom graph status` and the UI automatically flag only the affected flow(s) as `STALE`.
