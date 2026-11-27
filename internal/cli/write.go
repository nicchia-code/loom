package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/nicchia-code/loom/internal/loom"
)

func checkKind(kind string) error {
	if !loom.ValidKind(kind) {
		return fmt.Errorf("invalid kind %q (one of %s)", kind, strings.Join(loom.Kinds, ", "))
	}
	return nil
}

func checkNodeID(id string) error {
	if !loom.ValidNodeID(id) {
		return fmt.Errorf("invalid node id %q: use kebab-case segments separated by '/', e.g. auth/session", id)
	}
	return nil
}

// ensureFree fails if a node file for id exists, even an unparsable one.
func ensureFree(p *loom.Project, id string) error {
	if _, err := os.Stat(p.NodeFile(id)); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("node %q already exists (%s)", id, p.Rel(p.NodeFile(id)))
	}
	return nil
}

// warnDangling warns about edges and requirements pointing to missing targets.
// They are allowed so nodes can be created in any order; `loom check` reports them.
func (a *app) warnDangling(p *loom.Project, n *loom.Node) {
	for _, r := range n.Refs() {
		if p.Nodes[r.To] == nil {
			a.warnf("%s: %s %q does not exist yet", n.ID, r.Type, r.To)
		}
	}
	for _, req := range n.Requirements {
		if p.Reqs[req] == nil {
			a.warnf("%s: requirement %q does not exist", n.ID, req)
		}
	}
}

func newAddCmd(a *app) *cobra.Command {
	n := &loom.Node{}
	var body string
	cmd := &cobra.Command{
		Use:   "add <id>",
		Short: "Create a node",
		Example: `  loom add auth/session --kind component --title "Session management" \
    --summary "Issues and validates sessions" --part-of auth \
    --file "src/auth/session/**" --depends-on db/users --calls auth/token`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if err := checkNodeID(id); err != nil {
				return err
			}
			if err := checkKind(n.Kind); err != nil {
				return err
			}
			if strings.TrimSpace(n.Title) == "" {
				return errors.New("--title is required")
			}
			p, err := a.load()
			if err != nil {
				return err
			}
			if err := ensureFree(p, id); err != nil {
				return err
			}
			n.ID = id
			n.Body = loom.BodyFromText(body)
			a.warnDangling(p, n)
			if err := p.SaveNode(n); err != nil {
				return err
			}
			a.printf("created %s\n", n.Path)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&n.Kind, "kind", "", "node kind: "+strings.Join(loom.Kinds, ", ")+" (required)")
	f.StringVar(&n.Title, "title", "", "short title (required)")
	f.StringVar(&n.Summary, "summary", "", "one-line summary")
	f.StringArrayVar(&n.Files, "file", nil, "file path or glob relative to the project root (repeatable)")
	f.StringVar(&n.PartOf, "part-of", "", "parent node id")
	f.StringArrayVar(&n.DependsOn, "depends-on", nil, "node this one depends on (repeatable)")
	f.StringArrayVar(&n.Calls, "calls", nil, "node this one calls (repeatable)")
	f.StringArrayVar(&n.Requirements, "req", nil, "requirement id that applies (repeatable)")
	f.StringArrayVar(&n.Tags, "tag", nil, "tag (repeatable)")
	f.StringVar(&body, "body", "", "markdown description")
	return cmd
}

func newSetCmd(a *app) *cobra.Command {
	var kind, title, summary, partOf, body string
	var addFile, rmFile, addReq, rmReq, addTag, rmTag []string
	cmd := &cobra.Command{
		Use:   "set <id>",
		Short: "Change fields of a node",
		Example: `  loom set auth/session --summary "..." --add-file src/auth/x.ts --rm-file src/auth/y.ts
  loom set auth/session --part-of ""    # clear the parent`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.load()
			if err != nil {
				return err
			}
			n, err := node(p, args[0])
			if err != nil {
				return err
			}
			f := cmd.Flags()
			changed := false
			cmd.LocalFlags().VisitAll(func(fl *pflag.Flag) { changed = changed || fl.Changed })
			if !changed {
				return errors.New("nothing to change; see 'loom set --help'")
			}
			if f.Changed("kind") {
				if err := checkKind(kind); err != nil {
					return err
				}
				n.Kind = kind
			}
			if f.Changed("title") {
				n.Title = title
			}
			if f.Changed("summary") {
				n.Summary = summary
			}
			if f.Changed("part-of") {
				n.PartOf = partOf
			}
			if f.Changed("body") {
				n.Body = loom.BodyFromText(body)
			}
			for _, op := range []struct {
				list     *[]string
				add, rm  []string
				addLabel string
			}{
				{&n.Files, addFile, rmFile, "file"},
				{&n.Requirements, addReq, rmReq, "requirement"},
				{&n.Tags, addTag, rmTag, "tag"},
			} {
				for _, v := range op.add {
					if !loom.AddUnique(op.list, v) {
						a.warnf("%s already has %s %q", n.ID, op.addLabel, v)
					}
				}
				for _, v := range op.rm {
					if !loom.RemoveValue(op.list, v) {
						a.warnf("%s has no %s %q", n.ID, op.addLabel, v)
					}
				}
			}
			a.warnDangling(p, n)
			if err := p.SaveNode(n); err != nil {
				return err
			}
			a.printf("updated %s\n", n.Path)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&kind, "kind", "", "node kind")
	f.StringVar(&title, "title", "", "title")
	f.StringVar(&summary, "summary", "", "one-line summary")
	f.StringVar(&partOf, "part-of", "", "parent node id (empty to clear)")
	f.StringVar(&body, "body", "", "replace the markdown body")
	f.StringArrayVar(&addFile, "add-file", nil, "add a files entry (repeatable)")
	f.StringArrayVar(&rmFile, "rm-file", nil, "remove a files entry (repeatable)")
	f.StringArrayVar(&addReq, "add-req", nil, "add a requirement (repeatable)")
	f.StringArrayVar(&rmReq, "rm-req", nil, "remove a requirement (repeatable)")
	f.StringArrayVar(&addTag, "add-tag", nil, "add a tag (repeatable)")
	f.StringArrayVar(&rmTag, "rm-tag", nil, "remove a tag (repeatable)")
	return cmd
}

func newLinkCmd(a *app, link bool) *cobra.Command {
	var typ string
	use, short := "link <from> <to>", "Add an edge from one node to another"
	if !link {
		use, short = "unlink <from> <to>", "Remove an edge between two nodes"
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !slices.Contains(loom.EdgeTypes, typ) {
				return fmt.Errorf("invalid --type %q (one of %s)", typ, strings.Join(loom.EdgeTypes, ", "))
			}
			from, to := args[0], args[1]
			if from == to {
				return errors.New("a node cannot reference itself")
			}
			p, err := a.load()
			if err != nil {
				return err
			}
			n, err := node(p, from)
			if err != nil {
				return err
			}
			if !link {
				if !n.RemoveEdge(typ, to) {
					a.printf("%s has no %s edge to %s\n", from, typ, to)
					return nil
				}
				if err := p.SaveNode(n); err != nil {
					return err
				}
				a.printf("unlinked %s -%s-> %s\n", from, typ, to)
				return nil
			}
			if p.Nodes[to] == nil {
				if err := checkNodeID(to); err != nil {
					return err
				}
				a.warnf("%s does not exist yet", to)
			}
			prevParent := n.PartOf
			if !n.AddEdge(typ, to) {
				a.printf("%s already has %s %s\n", from, typ, to)
				return nil
			}
			if err := p.SaveNode(n); err != nil {
				return err
			}
			if typ == loom.EdgePartOf && prevParent != "" {
				a.printf("linked %s -%s-> %s (replaced %s)\n", from, typ, to, prevParent)
			} else {
				a.printf("linked %s -%s-> %s\n", from, typ, to)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&typ, "type", "", "edge type: "+strings.Join(loom.EdgeTypes, ", ")+" (required)")
	return cmd
}

func newMvCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "mv <old-id> <new-id>",
		Short: "Rename a node and rewrite every reference to it",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			oldID, newID := args[0], args[1]
			if err := checkNodeID(newID); err != nil {
				return err
			}
			p, err := a.load()
			if err != nil {
				return err
			}
			n, err := node(p, oldID)
			if err != nil {
				return err
			}
			if err := ensureFree(p, newID); err != nil {
				return err
			}
			referrers := p.ReferencedBy(oldID)
			moved := *n
			moved.ID = newID
			if err := p.SaveNode(&moved); err != nil {
				return err
			}
			if err := p.DeleteNode(oldID); err != nil {
				return err
			}
			for _, id := range referrers {
				r := p.Nodes[id]
				if r == nil { // the moved node referenced itself
					r = &moved
				}
				if r.ReplaceRef(oldID, newID) {
					if err := p.SaveNode(r); err != nil {
						return err
					}
				}
			}
			a.printf("moved %s -> %s", oldID, newID)
			if len(referrers) > 0 {
				a.printf("; updated references in %s", strings.Join(referrers, ", "))
			}
			a.printf("\n")
			return nil
		},
	}
}

func newRmCmd(a *app) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "rm <id>",
		Short: "Delete a node (refuses while other nodes reference it, unless --force)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			p, err := a.load()
			if err != nil {
				return err
			}
			if _, err := node(p, id); err != nil {
				return err
			}
			referrers := slices.DeleteFunc(p.ReferencedBy(id), func(s string) bool { return s == id })
			if len(referrers) > 0 && !force {
				return fmt.Errorf("%s is referenced by %s; update them first or use --force to drop those references", id, strings.Join(referrers, ", "))
			}
			for _, rid := range referrers {
				r := p.Nodes[rid]
				r.DropRef(id)
				if err := p.SaveNode(r); err != nil {
					return err
				}
			}
			if err := p.DeleteNode(id); err != nil {
				return err
			}
			a.printf("removed %s", id)
			if len(referrers) > 0 {
				a.printf("; dropped references in %s", strings.Join(referrers, ", "))
			}
			a.printf("\n")
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "also remove references to the node from other nodes")
	return cmd
}
