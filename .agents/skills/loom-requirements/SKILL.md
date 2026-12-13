---
name: loom-requirements
description: Use when the user states a project-wide constraint or decision (framework, library, convention) that future agents must follow: record it as a loom requirement.
---

# loom requirements

A requirement is a constraint every agent must respect ("the frontend uses
Next.js App Router", "UI components come from motiff", "money is integer
cents"). Its source lives in `.loom/requirements/<id>.md`; `loom sync`
publishes it as a skill `loom-req-<id>` in every configured skill directory
(`.claude/skills`, `.agents/skills`, …), so agents get it injected when
relevant.

## File format

```markdown
---
description: Use when writing or changing frontend code: the app uses Next.js App Router, never the pages router.
---
Rules, rationale, examples, links.
```

The `description` decides when the skill is injected. Write it as
"Use when <situation>: <what is imposed>". Name the situations concretely
(file types, tasks, libraries) so it triggers exactly when needed. Max 1024
characters. Id: kebab-case, at most 55 characters.

## Commands

```sh
loom req new use-nextjs --description "Use when ...: ..." --body "Details"
loom req ls                 # id + description
loom req show use-nextjs    # content + nodes that reference it
loom sync                   # regenerate skills after editing a source file
loom set <node> --add-req use-nextjs   # attach it to the nodes it governs
```

`loom req new` publishes the skill immediately. After editing or deleting a
file in `.loom/requirements/` by hand, run `loom sync`: it rewrites changed
skills and removes skills whose requirement is gone. `loom check` fails
while generated skills are out of sync.

Never edit the generated `loom-req-*` folders: they are overwritten.
Record a requirement only for decisions the user made or confirmed, not for
your own preferences.
