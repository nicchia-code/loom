package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type runner struct {
	t    *testing.T
	root string
}

func (r runner) run(args ...string) (string, error) {
	r.t.Helper()
	var out, errOut bytes.Buffer
	cmd := NewRootCmd(&out, &errOut)
	cmd.SetArgs(append(args, "--root", r.root))
	err := cmd.Execute()
	return out.String() + errOut.String(), err
}

func (r runner) ok(args ...string) string {
	r.t.Helper()
	out, err := r.run(args...)
	if err != nil {
		r.t.Fatalf("loom %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func TestEndToEnd(t *testing.T) {
	r := runner{t, t.TempDir()}
	os.MkdirAll(filepath.Join(r.root, "src/auth"), 0o755)
	os.WriteFile(filepath.Join(r.root, "src/auth/session.ts"), nil, 0o644)

	r.ok("init")
	r.ok("req", "new", "use-nextjs", "--description", "Use when writing frontend code: Next.js App Router")
	r.ok("add", "auth", "--kind", "module", "--title", "Auth", "--summary", "Authentication", "--file", "src/auth/")
	r.ok("add", "auth/session", "--kind", "component", "--title", "Session", "--part-of", "auth",
		"--file", "src/auth/session.ts", "--req", "use-nextjs")
	r.ok("add", "db", "--kind", "data", "--title", "DB", "--file", "src/auth/session.ts")
	r.ok("link", "auth/session", "db", "--type", "depends_on")
	if out := r.ok("link", "auth/session", "db", "--type", "depends_on"); !strings.Contains(out, "already") {
		t.Errorf("link not idempotent: %s", out)
	}
	// Cycle in depends_on: transitive deps must terminate.
	r.ok("link", "db", "auth/session", "--type", "depends_on")
	if out := r.ok("deps", "auth/session", "--depth", "0"); !strings.Contains(out, "(see above)") {
		t.Errorf("cycle not marked:\n%s", out)
	}

	if out := r.ok("tree"); out != "auth  [module]  Authentication\n  auth/session  [component]\ndb  [data]\n" {
		t.Errorf("tree:\n%s", out)
	}
	if out := r.ok("where", "src/auth/session.ts"); out != "src/auth/session.ts:\n  auth  [module]  Authentication\n  auth/session  [component]\n  db  [data]\n" {
		t.Errorf("where:\n%s", out)
	}

	out := r.ok("mv", "db", "store/db")
	if !strings.Contains(out, "updated references in auth/session") {
		t.Errorf("mv: %s", out)
	}
	show := r.ok("show", "auth/session")
	for _, want := range []string{"part_of: auth  [module]", "depends_on:\n  - store/db  [data]", "dependents:\n  - store/db", "use-nextjs — Use when writing frontend code"} {
		if !strings.Contains(show, want) {
			t.Errorf("show missing %q:\n%s", want, show)
		}
	}
	if _, err := os.Stat(filepath.Join(r.root, ".loom/nodes/db.md")); !os.IsNotExist(err) {
		t.Error("old node file still exists")
	}

	if _, err := r.run("rm", "store/db"); err == nil {
		t.Error("rm of referenced node should fail without --force")
	}
	r.ok("rm", "store/db", "--force")
	if out := r.ok("check"); !strings.HasSuffix(out, "0 errors, 0 warnings\n") {
		t.Errorf("check:\n%s", out)
	}

	// Hand-edit with a dangling edge: check fails, queries still work.
	os.WriteFile(filepath.Join(r.root, ".loom/nodes/auth/session.md"), []byte("---\nkind: component\ncalls: [ghost]\nfiles: [src/auth/session.ts]\n---\n"), 0o644)
	if out, err := r.run("check"); err == nil || !strings.Contains(out, `calls references missing node "ghost"`) {
		t.Errorf("check should fail: %v\n%s", err, out)
	}
}
