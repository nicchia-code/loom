---
kind: module
title: Agent harness sync generator
summary: Publishes embedded skills, requirement skills (loom-req-*), AGENTS.md, and CLAUDE.md
files:
  - internal/gen/**
depends_on:
  - core
  - assets
---

Synchronizes embedded loom-* skills and generated loom-req-* skills into configured skill_dirs, updates the loom block in AGENTS.md, and ensures CLAUDE.md is bootstrapped.
