package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicchia-code/loom/internal/graphui"
)

func TestGraphCmdJSON(t *testing.T) {
	r := runner{t, t.TempDir()}
	if err := os.MkdirAll(filepath.Join(r.root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.root, "src/app.ts"), []byte("export interface AppCfg { port: number }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r.ok("init")
	r.ok("add", "app", "--kind", "module", "--title", "App", "--file", "src/app.ts")

	out := r.ok("graph", "--json")
	var snap graphui.Snapshot
	if err := json.Unmarshal([]byte(out), &snap); err != nil {
		t.Fatalf("loom graph --json output invalid: %v\n%s", err, out)
	}
	if snap.Summary.NodeCount != 1 {
		t.Fatalf("expected 1 node, got %d", snap.Summary.NodeCount)
	}
	if len(snap.Nodes[0].Signals.Models) == 0 || snap.Nodes[0].Signals.Models[0] != "AppCfg" {
		t.Fatalf("expected AppCfg signal extracted, got %v", snap.Nodes[0].Signals.Models)
	}

	// Test `loom graph init --lang it --json`, writing a flow, `loom graph seal`, and `loom graph status --json`.
	initOut := r.ok("graph", "init", "--lang", "it", "--json")
	var bp graphui.InitBlueprint
	if err := json.Unmarshal([]byte(initOut), &bp); err != nil {
		t.Fatalf("loom graph init --json invalid: %v\n%s", err, initOut)
	}
	if bp.FlowsDir != ".loom/flows" || bp.Language != "it" {
		t.Fatalf("unexpected blueprint: %+v", bp)
	}

	flowYAML := `id: app-boot
title: App Boot
steps:
  - id: start
    kind: trigger
    label: Start App
    file: src/app.ts
tests:
  - id: boot-ok
    name: Boots cleanly
    kind: unit
    path: [start]
    file: src/app.ts
    command: "true"
`
	if err := os.WriteFile(filepath.Join(r.root, ".loom", "flows", "app-boot.yaml"), []byte(flowYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	sealOut := r.ok("graph", "seal", "--json")
	var sealed []graphui.SealResult
	if err := json.Unmarshal([]byte(sealOut), &sealed); err != nil {
		t.Fatalf("loom graph seal --json invalid: %v\n%s", err, sealOut)
	}
	if len(sealed) != 1 || sealed[0].ID != "app-boot" || sealed[0].FileCount != 1 {
		t.Fatalf("unexpected seal output: %+v", sealed)
	}

	dryOut := r.ok("graph", "test", "--dry-run", "--json")
	var dryRes graphui.TestRunSummary
	if err := json.Unmarshal([]byte(dryOut), &dryRes); err != nil {
		t.Fatalf("loom graph test --dry-run --json invalid: %v\n%s", err, dryOut)
	}
	if !dryRes.DryRun || len(dryRes.Preview) != 1 || len(dryRes.Records) != 0 {
		t.Fatalf("unexpected dry-run output: %+v", dryRes)
	}

	testOut := r.ok("graph", "test", "--json")
	var testRes graphui.TestRunSummary
	if err := json.Unmarshal([]byte(testOut), &testRes); err != nil {
		t.Fatalf("loom graph test --json invalid: %v\n%s", err, testOut)
	}
	if testRes.Passed != 1 || testRes.Failed != 0 || testRes.UntestedPaths != 0 {
		t.Fatalf("unexpected test summary: %+v", testRes)
	}

	statusOut := r.ok("graph", "status", "--json")
	var statusResp struct {
		Flows []graphui.FlowStatusSummary `json:"flows"`
	}
	if err := json.Unmarshal([]byte(statusOut), &statusResp); err != nil {
		t.Fatalf("loom graph status --json invalid: %v\n%s", err, statusOut)
	}
	if len(statusResp.Flows) != 1 || statusResp.Flows[0].Status != "fresh" {
		t.Fatalf("expected fresh flow in status, got %+v", statusResp.Flows)
	}
}

func TestGraphTestCLIStreaming(t *testing.T) {
	r := runner{t, t.TempDir()}
	if err := os.MkdirAll(filepath.Join(r.root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.root, "src/app.ts"), []byte("export const ok = true;\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r.ok("init")
	r.ok("add", "app", "--kind", "module", "--title", "App", "--file", "src/app.ts")
	r.ok("graph", "init", "--json")

	flowYAML := `id: app-stream
title: App Stream
steps:
  - id: start
    kind: trigger
    label: Start App
    file: src/app.ts
tests:
  - id: stream-ok
    name: Streams stdout cleanly
    kind: unit
    path: [start]
    file: src/app.ts
    command: 'echo "hello stream"'
`
	if err := os.WriteFile(filepath.Join(r.root, ".loom", "flows", "app-stream.yaml"), []byte(flowYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	r.ok("graph", "seal")

	out := r.ok("graph", "test")
	for _, want := range []string{
		"Running 1 flow test(s)...",
		"[1/1] RUN",
		"[1/1] PASS",
		"Summary: 1 passed, 0 failed, 0 blocked",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("loom graph test missing %q in output:\n%s", want, out)
		}
	}

	verboseOut := r.ok("graph", "test", "-v")
	if !strings.Contains(verboseOut, "| hello stream") {
		t.Fatalf("loom graph test -v missing live output line:\n%s", verboseOut)
	}

	jsonOut := r.ok("graph", "test", "--json")
	if strings.Contains(jsonOut, "Running ") {
		t.Fatalf("--json output polluted with banner:\n%s", jsonOut)
	}
	var parsed graphui.TestRunSummary
	if err := json.Unmarshal([]byte(jsonOut), &parsed); err != nil {
		t.Fatalf("loom graph test --json invalid: %v\n%s", err, jsonOut)
	}
	if parsed.Passed != 1 || parsed.Failed != 0 {
		t.Fatalf("unexpected JSON summary: %+v", parsed)
	}
}
