package graphui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func setupMiniLoomProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{".loom/nodes", ".loom/requirements", ".loom/flows", "src"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".loom/config.yaml"), []byte("version: 1\nskill_dirs:\n  - .agents/skills\nagents_file: AGENTS.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src/app.go"), []byte("package src\nfunc Run() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nodeYAML := "---\nkind: module\ntitle: App\nsummary: Sample module\nfiles:\n  - src/**\n---\nSample.\n"
	if err := os.WriteFile(filepath.Join(root, ".loom/nodes/app.md"), []byte(nodeYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	flowYAML := `id: sample-flow
title: Sample Flow
language: en
summary: Minimal test flow
trigger: cmd:run
steps:
  - id: entry
    kind: trigger
    label: Start
    node: app
    file: src/app.go
    lines: 1-2
    next:
      - to: done
        branch: ok
  - id: done
    kind: response
    label: Finish
tests:
  - id: happy-sample
    name: Sample passing test
    kind: unit
    path: [entry, done]
    command: "true"
`
	if err := os.WriteFile(filepath.Join(root, ".loom/flows/sample-flow.yaml"), []byte(flowYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestFlowSealAndSnapshotHappy(t *testing.T) {
	root := setupMiniLoomProject(t)
	results, err := SealFlows(root, nil)
	if err != nil {
		t.Fatalf("SealFlows failed: %v", err)
	}
	if len(results) != 1 || results[0].ID != "sample-flow" {
		t.Fatalf("unexpected seal results: %+v", results)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/graph", nil)
	rec := httptest.NewRecorder()
	NewHandler(root).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/graph status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var snap Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("invalid snapshot JSON: %v", err)
	}
	if len(snap.Flows) != 1 || snap.Flows[0].Status != "fresh" {
		t.Fatalf("expected 1 fresh flow, got %+v", snap.Flows)
	}
}

func TestFlowSealAndSnapshotError(t *testing.T) {
	root := setupMiniLoomProject(t)
	// Write a flow with an invalid step kind so SealFlows rejects it.
	if err := os.WriteFile(filepath.Join(root, ".loom/flows/broken.yaml"), []byte("id: broken\ntitle: Broken\nsteps:\n  - id: s1\n    kind: not_a_kind\n    label: Bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SealFlows(root, []string{"broken"}); err == nil {
		t.Fatal("expected SealFlows to fail on invalid step kind")
	}

	// GET /api/graph surfaces the broken flow as an error risk in the snapshot.
	req := httptest.NewRequest(http.MethodGet, "/api/graph", nil)
	rec := httptest.NewRecorder()
	NewHandler(root).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/graph status = %d, want 200", rec.Code)
	}
	var snap Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("invalid snapshot JSON: %v", err)
	}
	if snap.Summary.ErrorCount == 0 {
		t.Fatalf("expected snapshot error count > 0 for broken flow, got %+v", snap.Summary)
	}
}

func TestFlowRunTestsHappy(t *testing.T) {
	root := setupMiniLoomProject(t)
	if _, err := SealFlows(root, nil); err != nil {
		t.Fatalf("SealFlows failed: %v", err)
	}

	body := bytes.NewBufferString(`{"flowId":"sample-flow"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/tests/run", body)
	rec := httptest.NewRecorder()
	NewHandler(root).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/tests/run status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var summary TestRunSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("invalid summary JSON: %v", err)
	}
	if summary.Passed != 1 || summary.Failed != 0 {
		t.Fatalf("expected 1 passed, 0 failed; got %+v", summary)
	}
	if _, err := os.Stat(filepath.Join(root, ".loom", testResultsFile)); err != nil {
		t.Fatalf("expected persisted test results file: %v", err)
	}
}

func TestFlowRunTestsInvalidFilter(t *testing.T) {
	root := setupMiniLoomProject(t)
	body := bytes.NewBufferString(`{"flowId":"nonexistent-flow"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/tests/run", body)
	rec := httptest.NewRecorder()
	NewHandler(root).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/tests/run status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}
