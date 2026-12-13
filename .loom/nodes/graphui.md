---
kind: module
title: Visual flow canvas & HTTP server
summary: Builds architecture/flow snapshots, seals flow hashes, runs flow tests, and serves the embedded web UI
files:
  - internal/graphui/**
  - e2e/playwright.config.ts
  - e2e/tests/**
depends_on:
  - core
requirements:
  - single-binary-embed
---

Implements .loom/flows/*.yaml parsing and SHA-256 sealing, flow test execution with redacted output and persisted results, real-code snapshot synthesis, and the local HTTP server serving the embedded web UI.
