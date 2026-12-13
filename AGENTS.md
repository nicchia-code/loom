<!-- loom:begin -->
## loom: structured programming

This project describes itself in `.loom/`, managed with the `loom` CLI.

**Requirements** are project-wide constraints and decisions (framework, libraries,
conventions). They are published as skills named `loom-req-*` and loaded
automatically when relevant: follow them. They override your defaults.

**Structure** is an architecture graph of nodes (modules, components, flows, data,
externals) linked to the code. It is not loaded automatically: query it.

Before changing code:
- `loom where <file>` — which nodes own the file you are about to touch.
- `loom show <id>` — responsibilities, files, edges and requirements of a node.
- `loom deps <id>` / `loom deps <id> --reverse` — what it uses / what uses it.
- `loom tree`, `loom ls`, `loom search <text>` — orientation.
Query only what you need; do not read `.loom/nodes/` wholesale.

**Substantial new feature? Grill first — mandatory.** If a request would add a
node, add a dependency between modules, introduce an external service or
library, or create or change a requirement, use the `loom-grill` skill before
writing any code: interview the user in rounds until the design is settled and
confirmed. Use the graph to decide, not guesswork; when unsure, grill.
Skip only if the user explicitly says so.

After structural changes (new module or component, moved responsibility, new or
removed dependency, renamed or deleted code):
- update the graph, preferably with `loom add`, `loom set`, `loom link`,
  `loom unlink`, `loom mv`, `loom rm` (editing `.loom/nodes/*.md` by hand is allowed);
- finish with `loom check` and fix every error.

When the user settles a new project-wide constraint, record it with
`loom req new` (see the `loom-requirements` skill). Never edit generated
`loom-req-*` skill folders: edit `.loom/requirements/<id>.md` and run `loom sync`.

Visual flow canvas: when asked to run `loom graph init` or map/refresh
end-to-end flows in `.loom/flows/`, follow the `loom-graph` skill and finish
with `loom graph seal`.

Details: skills `loom-structure`, `loom-requirements`, `loom-grill`, `loom-graph`; `loom <command> --help`.
<!-- loom:end -->
