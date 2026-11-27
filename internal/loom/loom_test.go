package loom

import (
	"os"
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
