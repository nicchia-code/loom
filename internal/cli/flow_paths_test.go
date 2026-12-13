package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFlowInitNewHappy(t *testing.T) {
	r := runner{t, t.TempDir()}
	out := r.ok("init")
	if !strings.Contains(out, "initialized ") {
		t.Fatalf("expected initialized output, got:\n%s", out)
	}
	for _, rel := range []string{".loom/config.yaml", "AGENTS.md", "CLAUDE.md"} {
		if _, err := os.Stat(filepath.Join(r.root, rel)); err != nil {
			t.Errorf("expected %s to exist: %v", rel, err)
		}
	}
}

func TestFlowInitNewSyncError(t *testing.T) {
	r := runner{t, t.TempDir()}
	// Block AGENTS.md with a directory so sync fails when writing AGENTS.md.
	if err := os.Mkdir(filepath.Join(r.root, "AGENTS.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := r.run("init"); err == nil {
		t.Fatal("expected init to fail when AGENTS.md is a directory")
	}
}

func TestFlowInitExistingHappy(t *testing.T) {
	r := runner{t, t.TempDir()}
	r.ok("init")
	out := r.ok("init")
	if !strings.Contains(out, "already initialized; synced") {
		t.Fatalf("expected already initialized output, got:\n%s", out)
	}
}

func TestFlowInitExistingSyncError(t *testing.T) {
	r := runner{t, t.TempDir()}
	r.ok("init")
	if err := os.RemoveAll(filepath.Join(r.root, ".claude")); err != nil {
		t.Fatal(err)
	}
	// Block .claude with a regular file so embedded skill sync fails.
	if err := os.WriteFile(filepath.Join(r.root, ".claude"), []byte("block"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.run("init"); err == nil {
		t.Fatal("expected re-init to fail when .claude is a regular file")
	}
}

func TestFlowGraphMutationsHappy(t *testing.T) {
	r := runner{t, t.TempDir()}
	if err := os.WriteFile(filepath.Join(r.root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.ok("init")
	r.ok("add", "app", "--kind", "module", "--title", "App", "--summary", "Main app", "--file", "main.go")
	out := r.ok("check")
	if !strings.Contains(out, "0 errors") {
		t.Fatalf("expected 0 errors, got:\n%s", out)
	}
}

func TestFlowGraphMutationsCheckError(t *testing.T) {
	r := runner{t, t.TempDir()}
	if err := os.WriteFile(filepath.Join(r.root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.ok("init")
	addOut := r.ok("add", "app", "--kind", "module", "--title", "App", "--file", "main.go", "--depends-on", "missing-node")
	if !strings.Contains(addOut, "warning:") || !strings.Contains(addOut, "does not exist yet") {
		t.Fatalf("expected dangling dependency warning on add, got:\n%s", addOut)
	}
	out, err := r.run("check")
	if err == nil {
		t.Fatalf("expected check to fail on dangling dependency, got:\n%s", out)
	}
	if !strings.Contains(out, "missing-node") {
		t.Fatalf("expected missing-node error, got:\n%s", out)
	}
}

func TestFlowGraphMutationsInvalidInput(t *testing.T) {
	r := runner{t, t.TempDir()}
	r.ok("init")
	if _, err := r.run("add", "Bad_ID", "--kind", "module", "--title", "Bad"); err == nil {
		t.Fatal("expected invalid node id to fail")
	}
	if _, err := r.run("add", "app", "--kind", "invalid-kind", "--title", "Bad"); err == nil {
		t.Fatal("expected invalid kind to fail")
	}
	if _, err := r.run("add", "app", "--kind", "module"); err == nil {
		t.Fatal("expected missing title to fail")
	}
}

func TestFlowReqLifecycleHappy(t *testing.T) {
	r := runner{t, t.TempDir()}
	r.ok("init")
	out := r.ok("req", "new", "use-stdlib", "--description", "Use when writing helpers: prefer Go stdlib")
	if !strings.Contains(out, "loom-req-use-stdlib/SKILL.md") {
		t.Fatalf("expected generated skill path in output, got:\n%s", out)
	}
}

func TestFlowReqLifecyclePublishError(t *testing.T) {
	r := runner{t, t.TempDir()}
	r.ok("init")
	if err := os.RemoveAll(filepath.Join(r.root, ".claude")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.root, ".claude"), []byte("block"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.run("req", "new", "use-stdlib", "--description", "Use when writing helpers: prefer Go stdlib"); err == nil {
		t.Fatal("expected req new to fail when skill dir is blocked")
	}
}

func TestFlowReqLifecycleInvalidInput(t *testing.T) {
	r := runner{t, t.TempDir()}
	r.ok("init")
	if _, err := r.run("req", "new", "INVALID_ID", "--description", "Use when X: Y"); err == nil {
		t.Fatal("expected invalid requirement id to fail")
	}
	if _, err := r.run("req", "new", "valid-id"); err == nil {
		t.Fatal("expected missing description to fail")
	}
}
