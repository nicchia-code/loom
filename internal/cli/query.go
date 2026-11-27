package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicchia-code/loom/internal/loom"
)

type nodeBrief struct {
	ID      string `json:"id"`
	Kind    string `json:"kind,omitempty"`
	Title   string `json:"title,omitempty"`
	Summary string `json:"summary,omitempty"`
	Missing bool   `json:"missing,omitempty"`
}

func brief(p *loom.Project, id string) nodeBrief {
	n := p.Nodes[id]
	if n == nil {
		return nodeBrief{ID: id, Missing: true}
	}
	return nodeBrief{ID: id, Kind: n.Kind, Title: n.Title, Summary: n.Summary}
}

func briefs(p *loom.Project, ids []string) []nodeBrief {
	out := make([]nodeBrief, 0, len(ids))
	for _, id := range ids {
		out = append(out, brief(p, id))
	}
	return out
}

func (b nodeBrief) line() string {
	if b.Missing {
		return b.ID + "  (missing)"
	}
	return nodeLine(b.ID, b.Kind, b.Summary)
}

func newLsCmd(a *app) *cobra.Command {
	var kind, tag, under string
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List nodes: id [kind] summary",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := a.load()
			if err != nil {
				return err
			}
			ids := p.NodeIDs()
			if under != "" {
				if _, err := node(p, under); err != nil {
					return err
				}
				ids = p.Descendants(under)
				slices.Sort(ids)
			}
			var out []nodeBrief
			for _, id := range ids {
				n := p.Nodes[id]
				if (kind == "" || n.Kind == kind) && (tag == "" || slices.Contains(n.Tags, tag)) {
					out = append(out, brief(p, id))
				}
			}
			if a.json {
				return a.printJSON(nonNil(out))
			}
			for _, b := range out {
				a.printf("%s\n", b.line())
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "only nodes of this kind")
	cmd.Flags().StringVar(&tag, "tag", "", "only nodes with this tag")
	cmd.Flags().StringVar(&under, "under", "", "only descendants (via part_of) of this node")
	return cmd
}

type treeNode struct {
	nodeBrief
	Children []*treeNode `json:"children,omitempty"`
}

func newTreeCmd(a *app) *cobra.Command {
	var depth int
	cmd := &cobra.Command{
		Use:   "tree [id]",
		Short: "Show the part_of hierarchy (from the roots, or below id)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.load()
			if err != nil {
				return err
			}
			starts := p.Roots()
			if len(args) == 1 {
				if _, err := node(p, args[0]); err != nil {
					return err
				}
				starts = args
			}
			seen := map[string]bool{}
			var build func(id string, level int) *treeNode
			build = func(id string, level int) *treeNode {
				t := &treeNode{nodeBrief: brief(p, id)}
				seen[id] = true
				if depth > 0 && level >= depth {
					return t
				}
				for _, c := range p.Children[id] {
					if !seen[c] {
						t.Children = append(t.Children, build(c, level+1))
					}
				}
				return t
			}
			var trees []*treeNode
			for _, id := range starts {
				trees = append(trees, build(id, 0))
			}
			if a.json {
				return a.printJSON(nonNil(trees))
			}
			var print func(t *treeNode, indent string)
			print = func(t *treeNode, indent string) {
				a.printf("%s%s\n", indent, t.line())
				for _, c := range t.Children {
					print(c, indent+"  ")
				}
			}
			for _, t := range trees {
				print(t, "")
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&depth, "depth", 0, "maximum depth (0 = unlimited)")
	return cmd
}

type reqBrief struct {
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
	Missing     bool   `json:"missing,omitempty"`
}

type showView struct {
	*loom.Node
	Parent       *nodeBrief  `json:"parent,omitempty"`
	ChildNodes   []nodeBrief `json:"children"`
	DependsOnN   []nodeBrief `json:"depends_on"`
	Dependents   []nodeBrief `json:"dependents"`
	CallsN       []nodeBrief `json:"calls"`
	Callers      []nodeBrief `json:"callers"`
	Requirements []reqBrief  `json:"requirements"`
}

func newShowCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "show <id>...",
		Short: "Show nodes with their edges in both directions, requirements and body",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.load()
			if err != nil {
				return err
			}
			var views []showView
			for _, id := range args {
				n, err := node(p, id)
				if err != nil {
					return err
				}
				v := showView{
					Node:       n,
					ChildNodes: briefs(p, p.Children[id]),
					DependsOnN: briefs(p, n.DependsOn),
					Dependents: briefs(p, p.Dependents[id]),
					CallsN:     briefs(p, n.Calls),
					Callers:    briefs(p, p.Callers[id]),
				}
				if n.PartOf != "" {
					b := brief(p, n.PartOf)
					v.Parent = &b
				}
				for _, rid := range n.Requirements {
					if r := p.Reqs[rid]; r != nil {
						v.Requirements = append(v.Requirements, reqBrief{ID: rid, Description: r.Description})
					} else {
						v.Requirements = append(v.Requirements, reqBrief{ID: rid, Missing: true})
					}
				}
				views = append(views, v)
			}
			if a.json {
				return a.printJSON(views)
			}
			for i, v := range views {
				if i > 0 {
					a.printf("\n")
				}
				a.printShow(v)
			}
			return nil
		},
	}
}

func (a *app) printShow(v showView) {
	n := v.Node
	header := "# " + n.ID + " [" + n.Kind + "]"
	if n.Title != "" {
		header += " — " + n.Title
	}
	a.printf("%s\n", header)
	if n.Summary != "" {
		a.printf("summary: %s\n", n.Summary)
	}
	if len(n.Files) > 0 {
		a.printf("files: %s\n", strings.Join(n.Files, ", "))
	}
	if len(n.Tags) > 0 {
		a.printf("tags: %s\n", strings.Join(n.Tags, ", "))
	}
	if v.Parent != nil {
		a.printf("part_of: %s\n", v.Parent.line())
	}
	section := func(name string, items []nodeBrief) {
		if len(items) == 0 {
			return
		}
		a.printf("%s:\n", name)
		for _, b := range items {
			a.printf("  - %s\n", b.line())
		}
	}
	section("children", v.ChildNodes)
	section("depends_on", v.DependsOnN)
	section("dependents", v.Dependents)
	section("calls", v.CallsN)
	section("callers", v.Callers)
	if len(v.Requirements) > 0 {
		a.printf("requirements:\n")
		for _, r := range v.Requirements {
			if r.Missing {
				a.printf("  - %s  (missing)\n", r.ID)
			} else {
				a.printf("  - %s — %s\n", r.ID, r.Description)
			}
		}
	}
	if body := strings.TrimSpace(n.Body); body != "" {
		a.printf("\n%s\n", body)
	}
}

func newDepsCmd(a *app) *cobra.Command {
	var depth int
	var reverse bool
	var edge string
	cmd := &cobra.Command{
		Use:   "deps <id>",
		Short: "Show dependencies (depends_on, calls) of a node, or its dependents with --reverse",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if edge != loom.EdgeAll && edge != loom.EdgeDependsOn && edge != loom.EdgeCalls {
				return fmt.Errorf("invalid --edge %q (depends_on, calls or all)", edge)
			}
			p, err := a.load()
			if err != nil {
				return err
			}
			if _, err := node(p, args[0]); err != nil {
				return err
			}
			tree := p.Deps(args[0], depth, reverse, edge)
			if a.json {
				return a.printJSON(tree)
			}
			var print func(d *loom.DepNode, indent string)
			print = func(d *loom.DepNode, indent string) {
				line := indent
				if d.Edge != "" {
					line += "(" + d.Edge + ") "
				}
				switch {
				case d.Missing:
					line += d.ID + "  (missing)"
				default:
					line += nodeLine(d.ID, d.Kind, d.Summary)
				}
				if d.Seen {
					line += "  (see above)"
				}
				a.printf("%s\n", line)
				for _, c := range d.Children {
					print(c, indent+"  ")
				}
			}
			print(tree, "")
			return nil
		},
	}
	cmd.Flags().IntVar(&depth, "depth", 1, "levels to follow (0 = transitive, unlimited)")
	cmd.Flags().BoolVar(&reverse, "reverse", false, "follow incoming edges: dependents and callers")
	cmd.Flags().StringVar(&edge, "edge", loom.EdgeAll, "edge type: depends_on, calls or all")
	return cmd
}

func (a *app) resolveProjectPaths(p *loom.Project, args []string) ([]string, error) {
	// Relative paths are resolved from cwd, or from the root when cwd is outside the project.
	base, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(p.Rel(base), "../") {
		base = p.Root
	}
	rels := make([]string, 0, len(args))
	for _, arg := range args {
		abs := arg
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(base, arg)
		}
		rel := p.Rel(abs)
		if strings.HasPrefix(rel, "../") {
			return nil, fmt.Errorf("%s is outside the project root %s", arg, p.Root)
		}
		rels = append(rels, rel)
	}
	return rels, nil
}

func newWhereCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "where <path>...",
		Short: "Find the nodes whose files cover a path (or the nearest ones)",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.load()
			if err != nil {
				return err
			}
			rels, err := a.resolveProjectPaths(p, args)
			if err != nil {
				return err
			}
			var results []loom.WhereResult
			for _, rel := range rels {
				results = append(results, p.Where(rel))
			}
			if a.json {
				return a.printJSON(results)
			}
			for _, r := range results {
				switch {
				case len(r.Nodes) == 0:
					a.printf("%s: no node covers it\n", r.Path)
					continue
				case r.Near != "":
					a.printf("%s: no exact match; nodes rooted in %s/:\n", r.Path, r.Near)
				default:
					a.printf("%s:\n", r.Path)
				}
				for _, id := range r.Nodes {
					a.printf("  %s\n", brief(p, id).line())
				}
			}
			return nil
		},
	}
}

func newUncoveredCmd(a *app) *cobra.Command {
	var fail bool
	var excludes []string
	cmd := &cobra.Command{
		Use:   "uncovered [path...]",
		Short: "List project files not covered by any node's files patterns",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.load()
			if err != nil {
				return err
			}
			paths, err := a.resolveProjectPaths(p, args)
			if err != nil {
				return err
			}
			res, err := p.Uncovered(loom.UncoveredOptions{
				Paths:   paths,
				Exclude: excludes,
			})
			if err != nil {
				return err
			}
			if a.json {
				if err := a.printJSON(res); err != nil {
					return err
				}
			} else {
				for _, f := range res.Uncovered {
					a.printf("%s\n", f)
				}
			}
			if fail && len(res.Uncovered) > 0 {
				return errFailed
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&fail, "fail", false, "exit with code 1 if any uncovered files remain")
	cmd.Flags().StringSliceVar(&excludes, "exclude", nil, "glob pattern to exclude (repeatable)")
	return cmd
}

func newSearchCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "search <query>",
		Short: "Case-insensitive search in node ids, titles, summaries, tags and bodies",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.load()
			if err != nil {
				return err
			}
			hits := p.Search(strings.Join(args, " "))
			if a.json {
				return a.printJSON(nonNil(hits))
			}
			for _, h := range hits {
				a.printf("%s\n", nodeLine(h.ID, h.Kind, h.Summary))
				if h.Snippet != "" {
					a.printf("    … %s\n", h.Snippet)
				}
			}
			return nil
		},
	}
}

// nonNil makes empty results encode as [] instead of null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
