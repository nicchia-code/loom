package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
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
}
