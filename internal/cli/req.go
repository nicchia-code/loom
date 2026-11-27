package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicchia-code/loom/internal/gen"
	"github.com/nicchia-code/loom/internal/loom"
)

func newReqCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "req",
		Short: "Manage requirements (project-wide constraints published as skills)",
	}
	cmd.AddCommand(newReqNewCmd(a), newReqLsCmd(a), newReqShowCmd(a))
	return cmd
}

func newReqNewCmd(a *app) *cobra.Command {
	var description, body string
	cmd := &cobra.Command{
		Use:     "new <id>",
		Short:   "Create a requirement and publish its skill",
		Example: `  loom req new use-nextjs --description "Use when writing frontend code: the app uses Next.js App Router" --body "Never use the pages router."`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if !loom.ValidReqID(id) {
				return fmt.Errorf("invalid requirement id %q: kebab-case, at most 55 chars", id)
			}
			description = strings.TrimSpace(description)
			switch {
			case description == "":
				return errors.New(`--description is required: "Use when <situation>: <what is imposed>"`)
			case len(description) > loom.MaxDescription:
				return fmt.Errorf("--description is %d chars; max %d", len(description), loom.MaxDescription)
			}
			p, err := a.load()
			if err != nil {
				return err
			}
			if _, err := os.Stat(p.ReqFile(id)); !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("requirement %q already exists (%s)", id, p.Rel(p.ReqFile(id)))
			}
			r := &loom.Requirement{ID: id, Description: description, Body: loom.BodyFromText(body)}
			if err := p.SaveRequirement(r); err != nil {
				return err
			}
			a.printf("created %s\n", r.Path)
			rep, err := gen.SyncRequirements(p)
			for _, w := range rep.Written {
				a.printf("wrote %s\n", w)
			}
			for _, rm := range rep.Removed {
				a.printf("removed %s\n", rm)
			}
			return err
		},
	}
	cmd.Flags().StringVar(&description, "description", "", "when the requirement applies and what it imposes; becomes the skill description (required)")
	cmd.Flags().StringVar(&body, "body", "", "markdown details: rules, rationale, examples")
	return cmd
}

func newReqLsCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List requirements: id  description",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := a.load()
			if err != nil {
				return err
			}
			var out []reqBrief
			for _, id := range p.ReqIDs() {
				out = append(out, reqBrief{ID: id, Description: p.Reqs[id].Description})
			}
			if a.json {
				return a.printJSON(nonNil(out))
			}
			for _, r := range out {
				a.printf("%s  %s\n", r.ID, r.Description)
			}
			return nil
		},
	}
}

func newReqShowCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "show <id>",
		Short: "Show a requirement and the nodes that reference it",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.load()
			if err != nil {
				return err
			}
			r := p.Reqs[args[0]]
			if r == nil {
				return fmt.Errorf("no requirement %q; see 'loom req ls'", args[0])
			}
			nodes := p.NodesWithRequirement(r.ID)
			if a.json {
				return a.printJSON(struct {
					*loom.Requirement
					Nodes []string `json:"nodes"`
				}{r, nonNil(nodes)})
			}
			a.printf("# %s\ndescription: %s\n", r.ID, r.Description)
			if body := strings.TrimSpace(r.Body); body != "" {
				a.printf("\n%s\n", body)
			}
			if len(nodes) > 0 {
				a.printf("\nreferenced by:\n")
				for _, id := range nodes {
					a.printf("  - %s\n", brief(p, id).line())
				}
			}
			return nil
		},
	}
}
