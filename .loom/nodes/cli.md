---
kind: module
title: Command-line interface
summary: Cobra CLI entrypoint and subcommands for init, sync, graph queries, mutations, requirements, check, and graph UI
files:
  - cmd/loom/**
  - internal/cli/**
depends_on:
  - core
  - gen
  - graphui
---

Provides the loom binary entrypoint and Cobra subcommands (init, sync, ls, tree, show, deps, where, search, uncovered, add, set, link, unlink, mv, rm, req, check, graph) with shared --root and --json flags.
