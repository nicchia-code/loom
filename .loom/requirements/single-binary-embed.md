---
description: 'Use when adding skills, agent templates, or graph web UI assets: embed all runtime assets into the Go binary via embed.FS so loom stays a single self-contained binary.'
---

All built-in skills (assets/skills/**), agent instruction templates (assets/agents_block.md), and the visual graph UI (internal/graphui/web/**) must be embedded at compile time with Go's embed.FS. Do not introduce runtime dependencies on external files or separate frontend build steps.
