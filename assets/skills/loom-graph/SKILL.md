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

Read the candidate entrypoints (HTTP routes, frontend UI screens `ui:<path>`, CLI commands, webhooks, cron jobs) and the existing `.loom/nodes/` map. If flows already exist, focus on any flow marked `STALE` or `UNSEALED`.

## 2. Language rule (critical)

- Write all **human-facing fields** (`title`, `summary`, `steps[].label`, `steps[].summary`, `inputs`, `outputs`, `next[].label`, `risks[].message`) in the **language chosen by the user** (or match the conversation language if not specified), and set `language: <code e.g. it|en>` on each flow.
- **Never** modify, translate, or rename actual source code, file paths, route paths, or symbol names in the codebase.

## 3. Schematic, not code (4–7 steps per flow)

- Create **one file per end-to-end business flow**: `.loom/flows/<kebab-id>.yaml` (e.g. `create-link.yaml`, `user-signup.yaml`, `checkout-ui.yaml`, `stripe-webhook.yaml`).
- **Map both backend and frontend flows**: when the project has a frontend, do not map only backend API endpoints — create dedicated flows for **frontend user journeys** (pages/screens, forms, client-side validation/state, API calls via `external` or API routes, navigation, and inline UI error states) using `kind: ui` for screen/form/navigation steps.
- Keep each flow to **4–7 high-level business/architectural steps** tracing left-to-right:
  `trigger` -> `ui` / `auth` / `validate` -> `logic` -> `db_read` / `db_write` / `external` -> `response` / `ui` / `error`.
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
    kind: trigger          # trigger | ui | auth | validate | logic | db_read | db_write | external | response | error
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

Only when the user asks to generate or link automated tests for the flows, follow all three steps below in order:

### 7.1 Interview & align BEFORE writing any test code (mandatory)

Inspect every enumerated happy and unhappy path in `.loom/flows/*.yaml` (via `loom graph --json`) and identify all inputs, documents, external services, and environments needed. **First inspect installed toolchain & dependencies** (`package.json` in root/workspaces, `pyproject.toml`, `go.mod`, lockfiles) to see which test runners and libraries already exist. **Ask the user before writing tests** (using your harness's interactive question tool such as `ask_question` / `AskUserQuestion` when available, or a concise plain-text interview):

1. **Toolchain & missing dependencies** (`@playwright/test`, `vitest`, `jest`, `pytest`, `supertest`):
   - **Never** import packages or invoke runners that are not installed in the project without installing or confirming first.
   - If UI/E2E or integration tests require missing devDependencies (e.g. `@playwright/test`), ask whether to install them (e.g. `npm i -D @playwright/test && npx playwright install chromium` or `bun add -d @playwright/test`) or skip/defer those tests.
   - In monorepos, set `cwd:` on test entries (e.g. `cwd: apps/web`) where the sub-project's `node_modules` / config lives.
2. **Documents & file fixtures** (PDF, CSV, XLSX, images, uploads, structured payloads):
   - Ask whether the user wants to provide real sample documents (placed in e.g. `testdata/` and declared via `requires_files:`) or have synthetic fixtures generated.
   - Propose and confirm **realistic unhappy-path mutations**: corrupted/truncated bytes, empty 0-byte file, wrong MIME/extension, oversized file, malformed columns, or missing required fields.
3. **External APIs & secrets**:
   - Ask which `external` steps should use deterministic mocks/stubs by default vs. live sandbox calls gated by `requires_env:` (values stored only in unversioned `.env.test.local` / `.env.test` / `.env.local` / `.env`, all loaded automatically).
4. **Database & Auth setup**:
   - Confirm how DB/auth should run in tests (local test DB, isolated schema/rollback, or mock/stub) and which user roles/permissions must be exercised.
5. **UI / E2E tests**:
   - Confirm which flows need browser E2E tests (e.g. Playwright), the local `requires_url` / `webServer` startup command, and resilient selectors (`getByRole`, `getByLabel`, `data-testid`).

Present one concise **Test Plan** (paths covered + installed/needed dependencies + fixture/mutation strategy + mocks vs. `.env` keys) and wait for confirmation before writing test files.

### 7.2 Generate realistic fixtures & tests (happy + unhappy + UI)

- **Smoke-check 1 test first**: before generating a large batch of tests, run the command on **1 test** (e.g. `loom graph seal` + `loom graph test <single-flow>`) to confirm the runner resolves all imports and modules cleanly with zero missing-package errors.
- Cover **every** enumerated happy and unhappy path — do not skip unhappy branches or fake them with trivial always-passing assertions.
- For document/file unhappy paths, use **real mutated/corrupted fixtures** (e.g. truncated/corrupted PDF bytes, malformed CSV, empty upload, wrong MIME) derived from the agreed sample or synthetic baseline.
- **`unit` / `integration`**: API handlers, validation, auth, and DB writes (using the project's actually installed runner: `bun test`, `vitest`, `go test`, `pytest`, etc.).
- **`ui`**: Real browser end-to-end tests (e.g. Playwright, once `@playwright/test` is confirmed installed) for frontend `ui` flows, covering both happy user journeys (rendering, form submit, navigation, visible state updates) and unhappy UI states (inline validation messages, failed request error banners, auth redirects), using resilient selectors (`getByRole`, `getByLabel`, `data-testid`) and `requires_url` / `webServer`.
- **Secrets & Fixtures**: **Never** write secrets into `.loom/`. List only variable names in `requires_env: [STRIPE_TEST_KEY]` and fixture paths in `requires_files: [testdata/sample.pdf]`. Use `cwd:` when a test runs inside a monorepo subdirectory.

```yaml
tests:
  - id: happy-upload-invoice
    name: Parses and stores valid PDF invoice
    kind: integration        # unit | integration | ui
    path: [entry, validate-file, extract-data, save-invoice, ok-resp]
    file: tests/invoice-upload.test.ts
    command: bun test tests/invoice-upload.test.ts -t "valid PDF"
    requires_files: [testdata/invoice-valid.pdf]
  - id: unhappy-corrupted-pdf
    name: Rejects corrupted PDF bytes cleanly with 422
    kind: integration
    path: [entry, validate-file, err-invalid-file]
    file: tests/invoice-upload.test.ts
    command: bun test tests/invoice-upload.test.ts -t "corrupted PDF"
    requires_files: [testdata/invoice-corrupted.pdf]
  - id: unhappy-unauth-ui
    name: Redirects unauthenticated user in browser
    kind: ui
    path: [entry, check-auth, err-unauth]
    file: tests/e2e/invoices.spec.ts
    command: npx playwright test tests/e2e/invoices.spec.ts -g "unauthenticated"
    requires_url: http://127.0.0.1:3000
    requires_env: [SUPABASE_TEST_KEY]
```

### 7.3 Seal & preview first

```sh
loom graph seal
loom graph test --dry-run
```

Show the dry-run summary to the user so they can review tests and prerequisites (`READY` / `BLOCKED` — including any `missing package:` / `missing env:` / `missing file:` warnings — and `UNTESTED` counts) before running `loom graph test`; do **not** execute `loom graph test` until the user confirms or asks to run them.
