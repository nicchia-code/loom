package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/nicchia-code/loom/internal/gen"
	"github.com/nicchia-code/loom/internal/loom"
)

func newInitCmd(a *app) *cobra.Command {
	var skillDirs []string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create .loom/ in the current directory (or --root) and sync skills and AGENTS.md",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root := a.root
			if root == "" {
				root = "."
			}
			root, err := filepath.Abs(root)
			if err != nil {
				return err
			}
			cfgPath := filepath.Join(root, loom.Dir, loom.ConfigFile)
			_, statErr := os.Stat(cfgPath)
			existed := statErr == nil
			if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
				return statErr
			}
			if !existed {
				for _, d := range []string{loom.NodesDir, loom.ReqDir} {
					if err := os.MkdirAll(filepath.Join(root, loom.Dir, d), 0o755); err != nil {
						return err
					}
				}
				cfg := loom.DefaultConfig()
				if len(skillDirs) > 0 {
					cfg.SkillDirs = skillDirs
				}
				data, err := loom.EncodeYAML(cfg)
				if err != nil {
					return err
				}
				if err := os.WriteFile(cfgPath, data, 0o644); err != nil {
					return err
				}
			}
			p, issues := loom.Load(root)
			for _, is := range issues {
				if is.Severity == loom.SevError {
					a.warnf("%s: %s", is.Path, is.Msg)
				}
			}
			rep, err := gen.Sync(p)
			if err == nil && len(p.Nodes) == 0 {
				if unc, uerr := p.Uncovered(loom.UncoveredOptions{}); uerr == nil && len(unc.Uncovered) > 0 {
					rep.Hints = append(rep.Hints, "no nodes yet; ask your agent to run loom-bootstrap to map the project")
				}
			}
			a.printReport(rep)
			if err != nil {
				return err
			}
			if a.json {
				return nil
			}
			if existed {
				a.printf("already initialized; synced\n")
			} else {
				a.printf("initialized %s\n", filepath.Join(root, loom.Dir))
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&skillDirs, "skills-dir", nil, "skill directory to publish to, relative to the root (repeatable; default .claude/skills and .agents/skills)")
	return cmd
}

func newSyncCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "sync",
		Short: "Install loom skills, publish requirement skills, update the AGENTS.md block",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := a.load()
			if err != nil {
				return err
			}
			rep, err := gen.Sync(p)
			a.printReport(rep)
			return err
		},
	}
}

func (a *app) printReport(rep *gen.Report) {
	if rep == nil {
		return
	}
	if a.json {
		_ = a.printJSON(rep)
		return
	}
	for _, w := range rep.Written {
		a.printf("wrote %s\n", w)
	}
	for _, r := range rep.Removed {
		a.printf("removed %s\n", r)
	}
	for _, h := range rep.Hints {
		a.printf("hint: %s\n", h)
	}
	if len(rep.Written)+len(rep.Removed) == 0 {
		a.printf("already up to date\n")
	}
}
