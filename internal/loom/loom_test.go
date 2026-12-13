package loom

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseNode(t *testing.T) {
	src := "---\nkind: component\ntitle: Session\nfiles: [src/a.go]\ndepends_on: [db]\n---\n\nBody **text**\n"
	n, err := ParseNode("auth/session", ".loom/nodes/auth/session.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if n.Kind != "component" || n.Title != "Session" || !slices.Equal(n.DependsOn, []string{"db"}) || n.Body != "\nBody **text**\n" {
		t.Fatalf("unexpected node: %+v", n)
	}

	for name, bad := range map[string]string{
		"no frontmatter": "kind: module\n",
		"unterminated":   "---\nkind: module\n",
		"unknown field":  "---\nkind: module\ndepend_on: [x]\n---\n",
		"bad yaml":       "---\nkind: [\n---\n",
	} {
		if _, err := ParseNode("x", "x.md", []byte(bad)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestSaveNodePreservesBody(t *testing.T) {
	root := t.TempDir()
	body := "\n# Notes\n\n---\nnot frontmatter\n  indented\n\n"
	writeFile(t, filepath.Join(root, Dir, NodesDir, "a.md"), "---\ntags: [x]\nkind: module\n---"+"\n"+body)
	p, issues := Load(root)
	if len(issues) != 1 { // missing config warning only
		t.Fatalf("issues: %+v", issues)
	}
	n := p.Nodes["a"]
	n.Summary = "changed"
	if err := p.SaveNode(n); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p.NodeFile("a"))
	want := "---\nkind: module\nsummary: changed\ntags:\n  - x\n---\n" + body
	if string(data) != want {
		t.Fatalf("got:\n%q\nwant:\n%q", data, want)
	}
}

func TestCheck(t *testing.T) {
	root := t.TempDir()
	nodes := filepath.Join(root, Dir, NodesDir)
	writeFile(t, filepath.Join(root, "src", "a.go"), "package a\n")
	writeFile(t, filepath.Join(nodes, "a.md"), "---\nkind: module\nfiles: [src/a.go]\ndepends_on: [ghost]\nrequirements: [nope]\n---\n")
	writeFile(t, filepath.Join(nodes, "b.md"), "---\nkind: module\nfiles: [src/a.go]\npart_of: c\n---\n")
	writeFile(t, filepath.Join(nodes, "c.md"), "---\nkind: module\nfiles: [src/a.go]\npart_of: b\n---\n")
	writeFile(t, filepath.Join(nodes, "d.md"), "---\nkind: widget\nfiles: [\"src/**/*.rs\"]\n---\n")
	p, _ := Load(root)
	var got []string
	for _, is := range p.Check() {
		got = append(got, string(is.Severity)+" "+is.Path+": "+is.Msg)
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		`error .loom/nodes/a.md: depends_on references missing node "ghost"`,
		`error .loom/nodes/a.md: references missing requirement "nope"`,
		`part_of cycle: b -> c -> b`,
		`error .loom/nodes/d.md: invalid kind "widget"`,
		`warn .loom/nodes/d.md: files pattern "src/**/*.rs" matches nothing`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
	if n := strings.Count(all, "part_of cycle"); n != 1 {
		t.Errorf("cycle reported %d times:\n%s", n, all)
	}
}

func TestCheckExternalNodeNoAnchorWarning(t *testing.T) {
	root := t.TempDir()
	nodes := filepath.Join(root, Dir, NodesDir)
	writeFile(t, filepath.Join(nodes, "stripe.md"), "---\nkind: external\nsummary: Stripe API\n---\n")
	writeFile(t, filepath.Join(nodes, "orphan.md"), "---\nkind: module\nsummary: Unanchored module\n---\n")
	p, _ := Load(root)
	var got []string
	for _, is := range p.Check() {
		got = append(got, string(is.Severity)+" "+is.Path+": "+is.Msg)
	}
	all := strings.Join(got, "\n")
	if strings.Contains(all, "stripe.md") {
		t.Errorf("external node should not trigger unanchored warning, got:\n%s", all)
	}
	want := "warn .loom/nodes/orphan.md: no files and no children: node is not anchored to code"
	if !strings.Contains(all, want) {
		t.Errorf("missing %q in:\n%s", want, all)
	}
}

func TestWhere(t *testing.T) {
	p := &Project{Nodes: map[string]*Node{
		"auth":  {ID: "auth", Files: []string{"src/auth/"}},
		"ui":    {ID: "ui", Files: []string{"web/components/**/*.tsx"}},
		"entry": {ID: "entry", Files: []string{"./cmd/main.go"}},
	}}
	cases := []struct {
		path, near string
		nodes      []string
	}{
		{"src/auth/session/x.go", "", []string{"auth"}},
		{"web/components/a/b.tsx", "", []string{"ui"}},
		{"cmd/main.go", "", []string{"entry"}},
		{"web/components/a/b.css", "web/components", []string{"ui"}},
		{"cmd/other.go", "cmd", []string{"entry"}},
		{"docs/readme.md", "", nil},
	}
	for _, c := range cases {
		r := p.Where(c.path)
		if r.Near != c.near || !slices.Equal(r.Nodes, c.nodes) {
			t.Errorf("Where(%s) = %+v; want near=%q nodes=%v", c.path, r, c.near, c.nodes)
		}
	}
}

func TestUncovered(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, Dir, ConfigFile), "version: 1\nskill_dirs: [.claude/skills]\nagents_file: AGENTS.md\nignore:\n  - \"*.sum\"\n  - README.md\n")
	writeFile(t, filepath.Join(root, Dir, NodesDir, "auth.md"), "---\nkind: module\nfiles: [src/auth/]\n---\n")
	writeFile(t, filepath.Join(root, "src/auth/session.ts"), "export {}\n")
	writeFile(t, filepath.Join(root, "src/billing/invoice.ts"), "export {}\n")
	writeFile(t, filepath.Join(root, "go.sum"), "")
	writeFile(t, filepath.Join(root, "README.md"), "# app\n")
	writeFile(t, filepath.Join(root, "AGENTS.md"), "agents\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), "@AGENTS.md\n")
	writeFile(t, filepath.Join(root, ".claude/skills/loom-structure/SKILL.md"), "skill\n")
	writeFile(t, filepath.Join(root, "node_modules/pkg/index.js"), "js\n")

	p, issues := Load(root)
	if len(issues) != 0 {
		t.Fatalf("unexpected load issues: %+v", issues)
	}
	res, err := p.Uncovered(UncoveredOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 2 || res.Covered != 1 || !slices.Equal(res.Uncovered, []string{"src/billing/invoice.ts"}) {
		t.Fatalf("Uncovered = %+v; want total=2 covered=1 uncovered=[src/billing/invoice.ts]", res)
	}

	sub, err := p.Uncovered(UncoveredOptions{Paths: []string{"src/auth"}})
	if err != nil {
		t.Fatal(err)
	}
	if sub.Total != 1 || sub.Covered != 1 || len(sub.Uncovered) != 0 {
		t.Fatalf("Uncovered(src/auth) = %+v", sub)
	}

	excl, err := p.Uncovered(UncoveredOptions{Exclude: []string{"src/billing/**"}})
	if err != nil {
		t.Fatal(err)
	}
	if excl.Total != 1 || excl.Covered != 1 || len(excl.Uncovered) != 0 {
		t.Fatalf("Uncovered(exclude) = %+v", excl)
	}

	p.Config.Ignore = []string{"[invalid"}
	if issues := p.Check(); len(issues) == 0 || !strings.Contains(issues[0].Msg, "invalid ignore pattern") {
		t.Errorf("expected invalid ignore pattern issue, got %+v", issues)
	}
	if _, err := p.Uncovered(UncoveredOptions{}); err == nil {
		t.Error("expected error on invalid ignore pattern")
	}
}

func TestUncoveredGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init")
	writeFile(t, filepath.Join(root, ".gitignore"), "dist/\n*.log\n")
	writeFile(t, filepath.Join(root, "dist/bundle.js"), "js\n")
	writeFile(t, filepath.Join(root, "debug.log"), "log\n")
	writeFile(t, filepath.Join(root, "src/main.go"), "package main\n")
	writeFile(t, filepath.Join(root, "src/gone.go"), "package main\n")
	runGit("add", ".gitignore", "src/main.go", "src/gone.go")
	os.Remove(filepath.Join(root, "src/gone.go")) // unstaged deletion must be skipped
	writeFile(t, filepath.Join(root, "untracked.go"), "package main\n")
	writeFile(t, filepath.Join(root, Dir, NodesDir, "app.md"), "---\nkind: module\nfiles: [src/**]\n---\n")

	p, issues := Load(root)
	if len(issues) != 1 { // missing config warning only
		t.Fatalf("unexpected issues: %+v", issues)
	}
	res, err := p.Uncovered(UncoveredOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".gitignore", "untracked.go"}
	if res.Total != 3 || res.Covered != 1 || !slices.Equal(res.Uncovered, want) {
		t.Fatalf("UncoveredGit = %+v; want total=3 covered=1 uncovered=%v", res, want)
	}
}
