---
kind: module
title: Core domain & graph engine
summary: Loads, validates, queries, and persists .loom/ nodes, requirements, and uncovered files
files:
  - internal/loom/**
---

Owns the .loom/ data model (Project, Node, Requirement, Config), strict YAML frontmatter parsing, graph validation (check), reverse-edge indexing, queries (where, deps, search, tree), and uncovered file discovery.
