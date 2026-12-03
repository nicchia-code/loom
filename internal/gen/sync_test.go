package gen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicchia-code/loom/internal/loom"
)

func setup(t *testing.T) *loom.Project {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, loom.Dir, loom.ReqDir), 0o755); err != nil {
		t.Fatal(err)
	}
	p, _ := loom.Load(root)
	return p
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestSyncRequirementSkills(t *testing.T) {
	p := setup(t)
	if err := p.SaveRequirement(&loom.Requirement{ID: "x", Description: "Use when: x: y", Body: "\nRules.\n"}); err != nil {
		t.Fatal(err)
	}
	// A hand-made skill that happens to use the prefix must survive pruning.
	manual := filepath.Join(p.Root, ".claude/skills/loom-req-y/SKILL.md")
	if err := os.MkdirAll(filepath.Dir(manual), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(manual, []byte("---\nname: loom-req-y\n---\nmine\n"), 0o644)

	if _, err := Sync(p); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{".claude/skills", ".agents/skills"} {
		data, err := os.ReadFile(filepath.Join(p.Root, dir, "loom-req-x", "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(data), "---\nname: loom-req-x\ndescription: 'Use when: x: y'\n---\n") || !strings.HasSuffix(string(data), "\nRules.\n") {
			t.Errorf("%s: unexpected skill:\n%s", dir, data)
		}
		for _, s := range []string{"loom-structure", "loom-requirements", "loom-grill", "loom-bootstrap", "loom-graph"} {
			if !exists(filepath.Join(p.Root, dir, s, "SKILL.md")) {
				t.Errorf("%s: embedded skill %s missing", dir, s)
			}
		}
	}
	if issues := CheckSync(p); len(issues) != 0 {
		t.Fatalf("in sync expected, got %+v", issues)
	}

	// Editing the source makes check fail until the next sync.
	p.Reqs["x"].Description = "Use when z"
	if issues := CheckSync(p); len(issues) != 2 {
		t.Fatalf("want 2 out-of-sync issues, got %+v", issues)
	}

	// Deleting the requirement prunes the generated skill only.
	os.Remove(p.ReqFile("x"))
	p, _ = loom.Load(p.Root)
	rep, err := Sync(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Removed) != 2 || exists(filepath.Join(p.Root, ".claude/skills/loom-req-x")) {
		t.Errorf("generated skill not pruned: %+v", rep)
	}
	if !exists(manual) {
		t.Error("skill without marker was pruned")
	}
}

func TestAgentsFileBlock(t *testing.T) {
	p := setup(t)
	agents := filepath.Join(p.Root, "AGENTS.md")
	os.WriteFile(agents, []byte("# My project\n\nKeep this.\n"), 0o644)
	os.WriteFile(filepath.Join(p.Root, "CLAUDE.md"), []byte("custom\n"), 0o644)

	rep, err := Sync(p)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(agents)
	if !strings.HasPrefix(string(first), "# My project\n\nKeep this.\n\n<!-- loom:begin -->\n") || !strings.HasSuffix(string(first), "<!-- loom:end -->\n") {
		t.Fatalf("unexpected AGENTS.md:\n%s", first)
	}
	if len(rep.Hints) != 1 {
		t.Errorf("want CLAUDE.md hint, got %+v", rep.Hints)
	}
	if data, _ := os.ReadFile(filepath.Join(p.Root, "CLAUDE.md")); string(data) != "custom\n" {
		t.Error("existing CLAUDE.md was modified")
	}

	// Text after the block and an outdated block: replaced in place, not duplicated.
	stale := strings.Replace(string(first), "## loom", "## old loom", 1) + "\nFooter.\n"
	os.WriteFile(agents, []byte(stale), 0o644)
	if _, err := Sync(p); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(agents)
	if string(second) != string(first)+"\nFooter.\n" {
		t.Fatalf("block not replaced in place:\n%s", second)
	}

	os.WriteFile(agents, []byte("<!-- loom:begin -->\nbroken\n"), 0o644)
	if _, err := Sync(p); err == nil {
		t.Error("expected error for unterminated block")
	}
	if data, _ := os.ReadFile(agents); string(data) != "<!-- loom:begin -->\nbroken\n" {
		t.Error("file with unterminated block was modified")
	}
}

func TestClaudeMDCreated(t *testing.T) {
	p := setup(t)
	if _, err := Sync(p); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(p.Root, "CLAUDE.md")); string(data) != "@AGENTS.md\n" {
		t.Errorf("CLAUDE.md = %q", data)
	}
}
