---
name: loom-bootstrap
description: Use when onboarding an existing codebase into loom (after loom init, when .loom/nodes/ is empty, or when asked to map an existing project or uncovered files): explores the codebase, proposes architecture nodes, ignore patterns, and candidate requirements for user confirmation, then populates .loom/ and verifies with loom check and loom uncovered.
---

# loom bootstrap

Map an existing ("brownfield") codebase into `.loom/` cleanly without creating
noisy one-file nodes or unconfirmed requirements.

## 1. Explore first

Check what is already in `.loom/` and what files exist in the repo:

```sh
loom ls
loom req ls
loom uncovered
```

`loom uncovered` works incrementally: if some nodes already exist, focus on the
files it still reports.

Inspect project manifests (`go.mod`, `package.json`, `pyproject.toml`,
`Cargo.toml`, `docker-compose.yml`, etc.), directory structure, entrypoints,
data stores, external integrations, and key imports/calls between areas.

## 2. Draft the map

Follow `loom-structure` and `loom-requirements` conventions:
- **Nodes**: group cohesive packages/areas as `module`, distinct
  responsibilities inside them as `component` (`part_of` the module), schemas
  or stores as `data`, third-party services as `external`, and key end-to-end
  processes as `flow`. Do not create a node per file; anchor nodes via `files:`
  globs.
- **Edges**: capture meaningful `depends_on` and `calls` between nodes.
- **Ignore patterns**: list non-architectural contour files (lockfiles, static
  assets, generated files, CI config) as `ignore` globs in `.loom/config.yaml`
  instead of inventing dummy nodes.
- **Candidate requirements**: list project-wide technical decisions or
  conventions found in the code (framework, router, DB, auth, money/error
  handling) as `"Use when <situation>: <what is imposed>"`. Distinguish
  intentional rules from legacy accidents.

## 3. Propose and confirm

Present one concise summary to the user before writing anything:
1. Proposed nodes (`id`, `kind`, `part_of`, `files`, `depends_on`/`calls`,
   one-line `summary`).
2. Proposed `ignore` entries for `.loom/config.yaml` (if any).
3. Candidate `requirements` — ask which ones the user wants enforced as rules
   (never record unconfirmed requirements).

Wait for user confirmation and apply any requested adjustments. If your harness
provides a dedicated interactive question tool (e.g. `ask_question`,
`AskUserQuestion`), use it for confirmation and for choosing which candidate
requirements/ignores to keep (putting the recommended option first); fall back
to a plain-text confirmation prompt only when no question tool is available.

## 4. Write and verify

Populate `.loom/` using the CLI (and update `ignore:` in `.loom/config.yaml` if
confirmed):

```sh
loom add <id> --kind <kind> --title "..." --summary "..." --file "..." ...
loom link <from> <to> --type depends_on   # or calls / part_of
loom req new <id> --description "Use when ...: ..." --body "..."
```

Finish by validating consistency and coverage:

```sh
loom check
loom uncovered
```

Fix every `ERROR` from `loom check`, and ensure any remaining output from
`loom uncovered` is intentional (or covered/ignored as agreed).
