// Package cli implements the loom command line.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicchia-code/loom/internal/loom"
)

// errFailed signals a failure whose details were already printed.
var errFailed = errors.New("failed")

type app struct {
	out, errOut io.Writer
	root        string
	json        bool
}

// NewRootCmd builds the loom command tree writing to out and errOut.
func NewRootCmd(out, errOut io.Writer) *cobra.Command {
	a := &app{out: out, errOut: errOut}
	cmd := &cobra.Command{
		Use:   "loom",
		Short: "Structured programming for coding agents: requirements as skills, architecture as a queryable graph",
		Long: `loom keeps two kinds of project knowledge in .loom/:
  requirements  .loom/requirements/*.md, published as injected skills (loom-req-*)
  structure     .loom/nodes/**/*.md, an architecture graph queried through this CLI`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.SetOut(out)
	cmd.SetErr(errOut)
	cmd.PersistentFlags().StringVar(&a.root, "root", "", "project root (default: nearest parent directory containing .loom/)")
	cmd.PersistentFlags().BoolVar(&a.json, "json", false, "print JSON")
	cmd.AddCommand(
		newInitCmd(a), newSyncCmd(a),
		newLsCmd(a), newTreeCmd(a), newShowCmd(a), newDepsCmd(a), newWhereCmd(a), newSearchCmd(a), newUncoveredCmd(a),
		newAddCmd(a), newSetCmd(a), newLinkCmd(a, true), newLinkCmd(a, false), newMvCmd(a), newRmCmd(a),
		newReqCmd(a), newCheckCmd(a), newGraphCmd(a),
	)
	return cmd
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	cmd := NewRootCmd(os.Stdout, os.Stderr)
	if err := cmd.Execute(); err != nil {
		if !errors.Is(err, errFailed) {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		return 1
	}
	return 0
}

func (a *app) projectRoot() (string, error) {
	if a.root == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		return loom.FindRoot(cwd)
	}
	root, err := filepath.Abs(a.root)
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(filepath.Join(root, loom.Dir)); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("%s: %w", root, loom.ErrNoProject)
	}
	return root, nil
}

// load opens the project. Files that failed to parse are skipped with a
// one-line warning so queries keep working on a partially broken graph.
func (a *app) load() (*loom.Project, error) {
	root, err := a.projectRoot()
	if err != nil {
		return nil, err
	}
	p, issues := loom.Load(root)
	broken := 0
	for _, is := range issues {
		if is.Severity == loom.SevError {
			broken++
		}
	}
	if broken > 0 {
		a.warnf("%d file(s) in .loom could not be loaded; run 'loom check'", broken)
	}
	return p, nil
}

func (a *app) printf(format string, args ...any) { fmt.Fprintf(a.out, format, args...) }

func (a *app) warnf(format string, args ...any) {
	fmt.Fprintf(a.errOut, "warning: "+format+"\n", args...)
}

func (a *app) printJSON(v any) error {
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// node returns the node or an error listing similar ids.
func node(p *loom.Project, id string) (*loom.Node, error) {
	if n := p.Nodes[id]; n != nil {
		return n, nil
	}
	msg := fmt.Sprintf("no node %q", id)
	if s := p.Suggest(id); len(s) > 0 {
		msg += "; similar: " + strings.Join(s, ", ")
	}
	return nil, errors.New(msg)
}

// nodeLine formats the one-line listing used by ls, tree, deps and search.
func nodeLine(id, kind, summary string) string {
	line := id + "  [" + kind + "]"
	if summary != "" {
		line += "  " + summary
	}
	return line
}
