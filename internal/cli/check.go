package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicchia-code/loom/internal/gen"
	"github.com/nicchia-code/loom/internal/loom"
)

func newCheckCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Validate .loom: graph consistency, requirements, generated skills (exit 1 on errors)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := a.projectRoot()
			if err != nil {
				return err
			}
			p, issues := loom.Load(root)
			issues = append(issues, p.Check()...)
			issues = append(issues, gen.CheckSync(p)...)
			errs, warns := 0, 0
			for _, is := range issues {
				if is.Severity == loom.SevError {
					errs++
				} else {
					warns++
				}
			}
			if a.json {
				if err := a.printJSON(struct {
					Issues   []loom.Issue `json:"issues"`
					Errors   int          `json:"errors"`
					Warnings int          `json:"warnings"`
				}{nonNil(issues), errs, warns}); err != nil {
					return err
				}
			} else {
				for _, is := range issues {
					a.printf("%s %s: %s\n", strings.ToUpper(string(is.Severity)), is.Path, is.Msg)
				}
				a.printf("%d errors, %d warnings\n", errs, warns)
			}
			if errs > 0 {
				return errFailed
			}
			return nil
		},
	}
}
