package graphui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFlowLifecycleSealAndStaleness(t *testing.T) {
	root := setupFixtureProject(t)

	// 1. Init creates .loom/flows/ and extracts candidate entrypoints
	bp, err := InitFlowsContext(root, "it")
	if err != nil {
		t.Fatalf("InitFlowsContext: %v", err)
	}
	if bp.Language != "it" {
		t.Fatalf("expected Language=it, got %q", bp.Language)
	}
	if _, err := os.Stat(filepath.Join(root, ".loom", "flows")); err != nil {
		t.Fatalf(".loom/flows not created: %v", err)
	}
	if !contains(bp.CandidateEntrypoints, "/links") {
		t.Errorf("expected /links in CandidateEntrypoints, got %v", bp.CandidateEntrypoints)
	}

	// 2. Write an unsealed flow referencing src/routes/links.ts and internal/db/links.go
	flowPath := filepath.Join(root, ".loom", "flows", "create-link.yaml")
	flowYAML := `id: create-link
title: Crea Link Breve
language: it
trigger: POST /links
steps:
  - id: entry
    kind: trigger
    label: POST /links
    node: create-link-flow
    file: src/routes/links.ts
    lines: 5-7
    outputs: [body]
    next:
      - to: save
        branch: ok
  - id: save
    kind: db_write
    label: Save Link
    node: links-module
    file: internal/db/links.go
    lines: 2-6
    inputs: [body]
    outputs: [link]
    risks:
      - severity: warn
        message: Missing auth check before insert
    next:
      - to: done
        branch: ok
  - id: done
    kind: response
    label: 201 Created
`
	if err := os.WriteFile(flowPath, []byte(flowYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Unsealed before SealFlows
	flows, issues := LoadFlows(root)
	if len(issues) != 0 {
		t.Fatalf("unexpected flow validation issues: %+v", issues)
	}
	if len(flows) != 1 || flows[0].Status != "unsealed" || flows[0].Language != "it" {
		t.Fatalf("expected unsealed italian flow, got %+v", flows)
	}

	// 3. SealFlows stamps SHA-256 hashes -> status becomes fresh
	sealed, err := SealFlows(root, nil)
	if err != nil {
		t.Fatalf("SealFlows: %v", err)
	}
	if len(sealed) != 1 || sealed[0].FileCount != 2 {
		t.Fatalf("unexpected seal results: %+v", sealed)
	}

	flows, issues = LoadFlows(root)
	if len(issues) != 0 || flows[0].Status != "fresh" {
		t.Fatalf("expected fresh flow after seal, got status=%s issues=%+v", flows[0].Status, issues)
	}

	// 4. Snapshot includes flow and semantic StepRisk
	snap, err := BuildSnapshot(root)
	if err != nil {
		t.Fatalf("BuildSnapshot: %v", err)
	}
	if snap.Summary.FlowCount != 1 || snap.Summary.StaleFlowCount != 0 {
		t.Fatalf("unexpected flow summary: %+v", snap.Summary)
	}
	foundFlowRisk := false
	for _, r := range snap.Risks {
		if r.Category == "flow_risk" && r.FlowID == "create-link" && r.StepID == "save" {
			foundFlowRisk = true
			if !strings.Contains(r.AgentPrompt, "internal/db/links.go:2-6") {
				t.Errorf("expected file:lines in agentPrompt, got %q", r.AgentPrompt)
			}
		}
	}
	if !foundFlowRisk {
		t.Fatalf("expected flow_risk propagated to Snapshot.Risks")
	}

	// 5. Modify one referenced source file -> status becomes stale with exact StaleFiles
	srcFile := filepath.Join(root, "src", "routes", "links.ts")
	old, _ := os.ReadFile(srcFile)
	if err := os.WriteFile(srcFile, append(old, []byte("\n// modified\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	flows, _ = LoadFlows(root)
	if flows[0].Status != "stale" {
		t.Fatalf("expected stale flow after source edit, got %s", flows[0].Status)
	}
	if !contains(flows[0].StaleFiles, "src/routes/links.ts") || contains(flows[0].StaleFiles, "internal/db/links.go") {
		t.Fatalf("unexpected StaleFiles: %v", flows[0].StaleFiles)
	}

	snap, _ = BuildSnapshot(root)
	if snap.Summary.StaleFlowCount != 1 {
		t.Fatalf("expected StaleFlowCount=1, got %d", snap.Summary.StaleFlowCount)
	}
}

func TestFlowValidationRejectsBrokenNextTarget(t *testing.T) {
	root := setupFixtureProject(t)
	if _, err := InitFlowsContext(root, ""); err != nil {
		t.Fatal(err)
	}
	badYAML := `id: broken
title: Broken Flow
steps:
  - id: entry
    kind: trigger
    label: Start
    next:
      - to: nonexistent
`
	if err := os.WriteFile(filepath.Join(root, ".loom", "flows", "broken.yaml"), []byte(badYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	_, issues := LoadFlows(root)
	if len(issues) == 0 {
		t.Fatalf("expected validation error for missing next target")
	}
	if _, err := SealFlows(root, nil); err == nil {
		t.Fatalf("expected SealFlows to reject invalid flow")
	}
}

func TestFrontendUIEntrypointDiscoveryAndUIStepKind(t *testing.T) {
	root := setupFixtureProject(t)

	// Add a Next.js App Router page and a Pages API route (which should NOT be tagged as ui:)
	pageFile := filepath.Join(root, "src", "app", "dashboard", "page.tsx")
	if err := os.MkdirAll(filepath.Dir(pageFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pageFile, []byte("export default function DashboardPage() { return null; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	apiRoute := filepath.Join(root, "src", "pages", "api", "health.ts")
	if err := os.MkdirAll(filepath.Dir(apiRoute), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(apiRoute, []byte("export default function handler() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	bp, err := InitFlowsContext(root, "it")
	if err != nil {
		t.Fatalf("InitFlowsContext: %v", err)
	}
	if !contains(bp.CandidateEntrypoints, "ui:src/app/dashboard/page.tsx") {
		t.Fatalf("expected ui:src/app/dashboard/page.tsx in CandidateEntrypoints, got %v", bp.CandidateEntrypoints)
	}
	if contains(bp.CandidateEntrypoints, "ui:src/pages/api/health.ts") {
		t.Fatalf("did not expect API route to be classified as ui:, got %v", bp.CandidateEntrypoints)
	}

	uiFlow := `id: dashboard-ui
title: Flusso Dashboard Utente
language: it
trigger: User visits /dashboard
steps:
  - id: entry
    kind: trigger
    label: Apertura Dashboard
    file: src/app/dashboard/page.tsx
    lines: 1-1
    next:
      - to: render-list
        branch: ok
  - id: render-list
    kind: ui
    label: Render Lista e Form
    file: src/app/dashboard/page.tsx
    lines: 1-1
`
	if err := os.WriteFile(filepath.Join(root, ".loom", "flows", "dashboard-ui.yaml"), []byte(uiFlow), 0o644); err != nil {
		t.Fatal(err)
	}
	sealed, err := SealFlows(root, nil)
	if err != nil {
		t.Fatalf("SealFlows rejected ui step kind: %v", err)
	}
	if len(sealed) != 1 || sealed[0].ID != "dashboard-ui" {
		t.Fatalf("unexpected seal output: %+v", sealed)
	}
}
