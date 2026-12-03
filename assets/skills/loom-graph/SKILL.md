---
name: loom-graph
description: Use when the user runs `loom graph init` or asks to build, decompose, or refresh visual n8n-style flows in `.loom/flows/` for `loom graph`: inspects real code, splits the system into schematic 4-7 step end-to-end flows in the user's language (without modifying source code), and seals SHA-256 source hashes with `loom graph seal`.
---

# loom graph

Decompose a codebase into **clean, schematic n8n-style end-to-end flows** stored in `.loom/flows/<id>.yaml` so humans can audit business flows, data I/O, and semantic risks at a glance — without code noise or a tangled "hairball" graph.

## 1. Inspect the project blueprint

```sh
loom graph init --json
loom graph status
```

Read the candidate entrypoints (HTTP routes, CLI commands, webhooks, cron jobs, UI actions) and the existing `.loom/nodes/` map. If flows already exist, focus on any flow marked `STALE` or `UNSEALED`.

## 2. Language rule (critical)

- Write all **human-facing fields** (`title`, `summary`, `steps[].label`, `steps[].summary`, `inputs`, `outputs`, `next[].label`, `risks[].message`) in the **language chosen by the user** (or match the conversation language if not specified), and set `language: <code e.g. it|en>` on each flow.
- **Never** modify, translate, or rename actual source code, file paths, route paths, or symbol names in the codebase.

## 3. Schematic, not code (4–7 steps per flow)

- Create **one file per end-to-end business flow**: `.loom/flows/<kebab-id>.yaml` (e.g. `create-link.yaml`, `user-signup.yaml`, `stripe-webhook.yaml`).
- Keep each flow to **4–7 high-level business/architectural steps** tracing left-to-right:
  `trigger` -> `auth` / `validate` -> `logic` -> `db_read` / `db_write` / `external` -> `response` / `error`.
- **Absorb low-level plumbing** (JSON parsing, helper wrappers, trivial conditionals, logging) into meaningful domain steps instead of emitting a box for every function call.
- **Never put code snippets, syntax, or function calls** inside `label`, `summary`, `inputs`, `outputs`, or `risks`. Use clear conceptual names (e.g. `"Authenticated User"`, `"Order Total & Items"`).
- **Read the actual source files** so `file` and `lines` (e.g. `14-39`) remain accurate **background anchors** for SHA-256 staleness tracking (`loom graph seal`) and surgical agent fix prompts.

## 4. Flow YAML schema

```yaml
id: create-link
title: Create Short Link
language: en
summary: Validates link request, verifies user session, and persists short link
trigger: POST /links
tags: [api, links]
steps:
  - id: entry
    kind: trigger          # trigger | auth | validate | logic | db_read | db_write | external | response | error
    label: Receive Create Link Request
    node: links-api        # optional .loom/nodes/<id>
    file: src/routes/links.ts
    lines: 10-22
    summary: Accepts destination URL and optional custom slug
    outputs: [Destination URL, Custom slug]
    next:
      - to: check-auth
        branch: ok
  - id: check-auth
    kind: auth
    label: Verify User Session
    file: src/auth/session.ts
    lines: 5-18
    outputs: [Authenticated user]
    next:
      - to: save-link
        label: valid session
        branch: ok
      - to: err-unauth
        label: missing or expired session
        branch: error
  - id: save-link
    kind: db_write
    label: Persist Short Link
    node: links-db
    file: src/db/links.ts
    lines: 24-40
    inputs: [Authenticated user, Destination URL, Custom slug]
    outputs: [Created link record]
    risks:
      - severity: warn     # error | warn | info
        message: No duplicate-slug conflict handling before insert
    next:
      - to: ok-resp
        branch: ok
  - id: ok-resp
    kind: response
    label: Return Created Link
    inputs: [Created link record]
  - id: err-unauth
    kind: error
    label: Reject Unauthenticated Request
```

## 5. Identify genuine semantic risks

Attach `risks:` directly to the step where the risk lives (explained conceptually, without code dumps):
- `error`: mutating DB write without auth/ownership check, injection risk, secrets exposed in response, swallowed error in critical path.
- `warn`: missing input validation, unhandled external timeout/error branch, unbounded query without limit, missing duplicate/conflict check.
- `info`: missing tests or missing `.loom/requirements/` coverage on a critical step.

## 6. Seal and verify the graph (stop here for init / sync)

```sh
loom graph seal
loom graph status
```

`loom graph seal` validates every flow schema and locks SHA-256 `source_hashes` of all referenced files. Whenever a source file changes later, only the affected flow(s) become `STALE`.

**CRITICAL**: When the user only asks to init, map, sync, or refresh the graph, **stop here**. Do **not** generate test files or run `loom graph test` unless the user explicitly asks for tests.

## 7. Flow-Driven Automated Tests (`tests:` — ONLY when explicitly requested)

Only when the user asks to generate or link automated tests for the flows, cover the enumerated happy and unhappy paths:

- **`unit` / `integration`**: API handlers, validation, auth, and DB writes (using project runner: `bun test`, `vitest`, `go test`, `pytest`). Mock/stub `external` APIs by default so tests run fast and offline.
- **`ui`**: End-to-end browser tests (e.g. Playwright) using resilient selectors (`getByRole`, `getByLabel`, `data-testid`) and `requires_url` / Playwright `webServer` config.
- **Secrets & Fixtures**: **Never** write secrets into `.loom/`. List only variable names in `requires_env: [STRIPE_TEST_KEY]` (read from unversioned `.env.test.local` / `.env.test` / `.env`) and fixture paths in `requires_files`.

```yaml
tests:
  - id: happy-create-link
    name: Creates short link for authenticated user
    kind: integration        # unit | integration | ui
    path: [entry, check-auth, save-link, ok-resp]
    file: tests/links.test.ts
    command: bun test tests/links.test.ts -t "creates short link"
  - id: unhappy-unauth
    name: Rejects unauthenticated request with 401
    kind: ui
    path: [entry, check-auth, err-unauth]
    file: tests/e2e/links.spec.ts
    command: npx playwright test tests/e2e/links.spec.ts -g "unauthenticated"
    requires_url: http://127.0.0.1:3000
    requires_env: [SUPABASE_TEST_KEY]
```

After adding `tests:`, run `loom graph seal` and preview them with `loom graph test --dry-run` (do not execute `loom graph test` unless the user asks to run them).
