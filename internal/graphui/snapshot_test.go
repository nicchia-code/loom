package graphui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicchia-code/loom/internal/loom"
)

func setupFixtureProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	writeFile := func(rel, content string) {
		t.Helper()
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeFile(".loom/config.yaml", "version: 1\nskill_dirs:\n  - .claude/skills\nagents_file: AGENTS.md\n")
	writeFile(".loom/requirements/require-auth.md", "---\ndescription: All mutations must validate user auth\n---\nEnforce session checks.\n")

	writeFile("src/routes/links.ts", `
export interface CreateLinkInput {
  url: string;
}
app.post("/links", async (c) => {
  return fetch("https://api.stripe.com/v1/charges");
});
`)
	writeFile("internal/db/links.go", `package db
type LinkRecord struct {
	ID string
}
func Save() {}
`)
	writeFile("src/orphan.ts", "export const orphan = true;\n")

	p, _ := loom.Load(root)
	for _, n := range []*loom.Node{
		{
			ID:           "create-link-flow",
			Kind:         "flow",
			Title:        "Create Link Flow",
			Summary:      "Handles POST /links",
			Files:        []string{"src/routes/*.ts"},
			Calls:        []string{"links-module", "missing-target"},
			Requirements: []string{"require-auth"},
		},
		{
			ID:      "ui-card",
			Kind:    "component",
			Title:   "Link Card",
			Summary: "Renders link item",
			PartOf:  "links-module",
		},
		{
			ID:        "links-module",
			Kind:      "module",
			Title:     "Links Module",
			Files:     []string{"internal/db/links.go"},
			DependsOn: []string{"links-db"},
			Calls:     []string{"stripe-ext"},
		},
		{
			ID:   "links-db",
			Kind: "data",
			Title: "Links Table",
		},
		{
			ID:    "stripe-ext",
			Kind:  "external",
			Title: "Stripe",
		},
	} {
		if err := p.SaveNode(n); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

func TestBuildSnapshotSignalsAndRisks(t *testing.T) {
	root := setupFixtureProject(t)

	snap, err := BuildSnapshot(root)
	if err != nil {
		t.Fatalf("BuildSnapshot: %v", err)
	}

	if snap.Summary.NodeCount != 5 {
		t.Fatalf("expected 5 nodes, got %d", snap.Summary.NodeCount)
	}
	if snap.Summary.RequirementCount != 1 {
		t.Fatalf("expected 1 requirement, got %d", snap.Summary.RequirementCount)
	}
	if snap.Uncovered.Total != 3 || snap.Uncovered.Covered != 2 {
		t.Fatalf("unexpected coverage: %+v", snap.Uncovered)
	}

	nodeMap := map[string]GraphNode{}
	for _, n := range snap.Nodes {
		nodeMap[n.ID] = n
	}

	flow := nodeMap["create-link-flow"]
	if !contains(flow.Signals.Routes, "/links") {
		t.Errorf("expected route /links extracted, got %v", flow.Signals.Routes)
	}
	if !contains(flow.Signals.Models, "CreateLinkInput") {
		t.Errorf("expected model CreateLinkInput extracted, got %v", flow.Signals.Models)
	}
	if !contains(flow.Signals.Externals, "fetch") || !contains(flow.Signals.Externals, "stripe") {
		t.Errorf("expected external signals fetch/stripe, got %v", flow.Signals.Externals)
	}
	if flow.Signals.LineCount == 0 {
		t.Errorf("expected positive line count for flow")
	}

	mod := nodeMap["links-module"]
	if !contains(mod.Signals.Models, "LinkRecord") {
		t.Errorf("expected Go struct LinkRecord extracted, got %v", mod.Signals.Models)
	}

	// Verify edges including broken edge
	hasBroken := false
	hasPartOf := false
	for _, e := range snap.Edges {
		if e.From == "create-link-flow" && e.To == "missing-target" && e.Missing {
			hasBroken = true
		}
		if e.From == "ui-card" && e.To == "links-module" && e.Type == loom.EdgePartOf {
			hasPartOf = true
		}
	}
	if !hasBroken {
		t.Errorf("expected missing-target broken edge")
	}
	if !hasPartOf {
		t.Errorf("expected part_of edge from ui-card to links-module")
	}

	// Verify risks include broken_edge and uncovered, each with agentPrompt
	hasBrokenRisk := false
	hasUncoveredRisk := false
	for _, r := range snap.Risks {
		if strings.TrimSpace(r.AgentPrompt) == "" {
			t.Errorf("risk %s has empty agentPrompt", r.ID)
		}
		if r.Category == "broken_edge" && r.Severity == "error" {
			hasBrokenRisk = true
		}
		if r.Category == "uncovered" {
			hasUncoveredRisk = true
		}
	}
	if !hasBrokenRisk || !hasUncoveredRisk {
		t.Errorf("missing expected risks: broken=%v uncovered=%v", hasBrokenRisk, hasUncoveredRisk)
	}
}

func TestHTTPHandler(t *testing.T) {
	root := setupFixtureProject(t)
	h := NewHandler(root)

	// 1. GET /
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Loom Graph") {
		t.Fatalf("GET / failed: code=%d", rec.Code)
	}

	// 2. GET /api/graph
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/graph", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/graph failed: code=%d", rec.Code)
	}
	var snap Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("invalid /api/graph json: %v", err)
	}
	if len(snap.Nodes) != 5 {
		t.Fatalf("expected 5 nodes in /api/graph, got %d", len(snap.Nodes))
	}

	// 3. GET /api/file valid
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/file?path=src/routes/links.ts", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "CreateLinkInput") {
		t.Fatalf("GET /api/file failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 4. GET /api/file path traversal blocked
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/file?path=../../etc/passwd", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on path traversal, got %d", rec.Code)
	}
}

func contains(list []string, item string) bool {
	for _, s := range list {
		if s == item {
			return true
		}
	}
	return false
}
