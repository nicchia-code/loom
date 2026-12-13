---
name: loom-structure
description: Use when exploring or modifying code in a project with a .loom/ directory: query the architecture graph with the loom CLI and keep it updated after structural changes.
---

# loom structure graph

`.loom/nodes/` holds an architecture graph: one markdown file per node, YAML
frontmatter for the machine-readable part, free markdown body for the prose.
Query it through the `loom` CLI so you load only the slice you need.

## Data model

Node id = path under `.loom/nodes/` without `.md`, kebab-case segments joined
by `/` (e.g. `auth/session` → `.loom/nodes/auth/session.md`).

```yaml
---
kind: component            # module | component | flow | data | external
title: Session management
summary: Issues and validates user sessions   # one line, shown in every listing
files: [src/auth/session.ts, "src/auth/session/**"]  # globs relative to the project root
part_of: auth              # parent node (hierarchy)
depends_on: [db/users]     # needs this node to work
calls: [auth/token]        # invokes this node at runtime
requirements: [use-nextjs] # loom requirements that apply here
tags: [security]
---
Responsibilities, invariants, key decisions, gotchas.
```

Kinds:
- `module`: a cohesive area of the codebase (package, app, bounded context).
- `component`: a unit with one responsibility inside a module.
- `flow`: a cross-cutting process (signup, checkout, build pipeline).
- `data`: a schema, store, or important data structure.
- `external`: a third-party service or system outside the repo.

## Explore (before changing code)

```sh
loom where src/auth/session.ts     # nodes owning a file (or the nearest ones)
loom show auth/session             # full node: edges both ways, requirements, body
loom show auth db/users            # several at once
loom deps auth/session             # direct dependencies (depends_on + calls)
loom deps auth/session --reverse   # who depends on / calls it: impact of a change
loom deps auth/session --depth 0   # transitive closure
loom deps x --edge calls           # only one edge type
loom tree [id] [--depth n]         # part_of hierarchy
loom ls [--kind k] [--tag t] [--under id]
loom search "rate limit"           # id, title, summary, tags, body
```
Every query accepts `--json`.

Workflow: `where` the files you will touch → `show` the owning nodes →
`deps --reverse` to see what your change can break.
If what you found means the change adds nodes, cross-module edges, external
dependencies or requirements, it is a substantial feature: run the
`loom-grill` skill with the user before writing code.

## Update (after structural changes)

Update the graph in the same task as the code change. Prefer the CLI; editing
the files by hand is allowed when it is simpler (e.g. rewriting a body).

```sh
loom add billing/invoice --kind component --title "Invoice generation" \
  --summary "Builds and numbers invoices" --part-of billing \
  --file "src/billing/invoice/**" --depends-on db/orders --calls pdf/render \
  --req use-decimal-money --body "Invoice numbers are gapless per year."
loom set billing/invoice --summary "..." --add-file src/x.ts --rm-file src/y.ts
loom set billing/invoice --add-req r --rm-req r --add-tag t --rm-tag t
loom link a b --type depends_on     # depends_on | calls | part_of
loom unlink a b --type calls
loom mv old/id new/id               # rewrites every reference
loom rm id [--force]                # --force also drops references to it
loom check                          # always finish with this; fix every ERROR
```

When to create a node: something with its own responsibility that another
agent would need to find or reason about. Not every file: a node usually
covers a folder or a few files via globs. Keep `summary` to one line; put
details in the body. When code moves, update `files`; when a dependency
appears or disappears, `link`/`unlink`.

`loom check` reports dangling edges, part_of cycles, invalid kinds, missing
requirements, out-of-sync requirement skills (errors) and patterns matching
nothing or nodes not anchored to code (warnings).
