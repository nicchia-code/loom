package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/nicchia-code/loom/internal/graphui"
	"github.com/nicchia-code/loom/internal/loom"
)

func newGraphCmd(a *app) *cobra.Command {
	var (
		host   string
		port   int
		noOpen bool
	)
	cmd := &cobra.Command{
		Use:   "graph",
		Short: "Open an interactive n8n-style visual graph of flows, nodes, code data and risks",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			root, err := a.projectRoot()
			if err != nil {
				return err
			}
			if a.json {
				snap, err := graphui.BuildSnapshot(root)
				if err != nil {
					return err
				}
				return a.printJSON(snap)
			}

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return graphui.Serve(ctx, root, host, port, !noOpen)
		},
	}
	cmd.Flags().StringVar(&host, "host", "127.0.0.1", "bind host")
	cmd.Flags().IntVar(&port, "port", 4173, "bind port (0 for ephemeral)")
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "do not automatically open the browser")

	cmd.AddCommand(
		newGraphInitCmd(a),
		newGraphSealCmd(a),
		newGraphStatusCmd(a),
		newGraphTestCmd(a),
	)
	return cmd
}

func newGraphInitCmd(a *app) *cobra.Command {
	var lang string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Prepare .loom/flows/ and print an agent blueprint to decompose the codebase into n8n flows",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			root, err := a.projectRoot()
			if err != nil {
				return err
			}
			bp, err := graphui.InitFlowsContext(root, lang)
			if err != nil {
				return err
			}
			if a.json {
				return a.printJSON(bp)
			}

			a.printf("Initialized %s/ in %s\n\n", bp.FlowsDir, bp.ProjectRoot)
			if bp.Language != "" {
				a.printf("Flow prose language: %s\n\n", bp.Language)
			}
			a.printf("Nodes (%d):\n", len(bp.NodesSummary))
			for _, n := range bp.NodesSummary {
				a.printf("  - %s [%s] (%d files)\n", n.ID, n.Kind, len(n.ResolvedFiles))
			}
			if len(bp.CandidateEntrypoints) > 0 {
				a.printf("\nCandidate entrypoints (%d):\n", len(bp.CandidateEntrypoints))
				for _, ep := range bp.CandidateEntrypoints {
					a.printf("  - %s\n", ep)
				}
			}
			if len(bp.ExistingFlows) > 0 {
				a.printf("\nExisting flows (%d):\n", len(bp.ExistingFlows))
				for _, fl := range bp.ExistingFlows {
					a.printf("  - %-24s [%s] (%d steps)\n", fl.ID, strings.ToUpper(fl.Status), fl.StepCount)
				}
			}
			a.printf("\nFlow YAML schema example:\n%s\n\nNext steps:\n", bp.SchemaExample)
			for i, step := range bp.NextSteps {
				a.printf("  %d. %s\n", i+1, step)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&lang, "lang", "", "human language for flow titles, labels, summaries and risks (default: match conversation)")
	return cmd
}

func newGraphSealCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "seal [flow-id...]",
		Short: "Validate .loom/flows/*.yaml and lock SHA-256 source_hashes",
		RunE: func(_ *cobra.Command, args []string) error {
			root, err := a.projectRoot()
			if err != nil {
				return err
			}
			results, err := graphui.SealFlows(root, args)
			if err != nil {
				return err
			}
			if a.json {
				return a.printJSON(results)
			}
			if len(results) == 0 {
				a.printf("No flows found in .loom/flows/.\n")
				return nil
			}
			for _, res := range results {
				a.printf("SEALED  %-24s (%d file(s))  %s\n", res.ID, res.FileCount, res.Path)
			}
			return nil
		},
	}
}

func newGraphStatusCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show fresh/stale/unsealed status for all .loom/flows/*.yaml",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			root, err := a.projectRoot()
			if err != nil {
				return err
			}
			flows, issues := graphui.LoadFlows(root)
			summaries := make([]graphui.FlowStatusSummary, 0, len(flows))
			for _, fl := range flows {
				summaries = append(summaries, graphui.FlowStatusSummary{
					ID:           fl.ID,
					Title:        fl.Title,
					Path:         fl.Path,
					Status:       fl.Status,
					StepCount:    len(fl.Steps),
					RiskCount:    fl.RiskCount,
					StaleFiles:   fl.StaleFiles,
					MissingFiles: fl.MissingFiles,
				})
			}

			if a.json {
				return a.printJSON(struct {
					Flows  []graphui.FlowStatusSummary `json:"flows"`
					Issues []loom.Issue                `json:"issues"`
				}{summaries, nonNil(issues)})
			}

			if len(summaries) == 0 {
				a.printf("No flows in .loom/flows/. Run 'loom graph init' and use the loom-graph skill.\n")
			} else {
				for _, s := range summaries {
					a.printf("%-9s %-24s (%d steps, %d risks)  %s\n", strings.ToUpper(s.Status), s.ID, s.StepCount, s.RiskCount, s.Path)
					if len(s.StaleFiles) > 0 {
						a.printf("          changed: %s\n", strings.Join(s.StaleFiles, ", "))
					}
					if len(s.MissingFiles) > 0 {
						a.printf("          missing: %s\n", strings.Join(s.MissingFiles, ", "))
					}
				}
			}

			hasErr := false
			for _, is := range issues {
				if is.Severity == loom.SevError {
					hasErr = true
				}
				a.printf("%s %s: %s\n", strings.ToUpper(string(is.Severity)), is.Path, is.Msg)
			}
			if hasErr {
				return errFailed
			}
			return nil
		},
	}
}

func newGraphTestCmd(a *app) *cobra.Command {
	var (
		kind    string
		dryRun  bool
		verbose bool
	)
	cmd := &cobra.Command{
		Use:   "test [flow-id...]",
		Short: "Run deterministic flow tests (loading unversioned .env) and save results for loom graph",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := a.projectRoot()
			if err != nil {
				return err
			}

			runCtx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			opts := graphui.RunTestsOptions{
				FlowIDs: args,
				Kind:    kind,
				DryRun:  dryRun,
			}

			tty := isTTY(a.out)
			headerPrinted := false
			runStart := time.Now()
			if !a.json && !dryRun {
				opts.OnEvent = func(ev graphui.TestEvent) {
					switch ev.Type {
					case "start":
						if !headerPrinted {
							a.printf("Running %d flow test(s)...\n\n", ev.Total)
							headerPrinted = true
						}
						if tty && !verbose {
							a.printf("\r\033[K[%d/%d] %s %-20s %-22s [%s] %s",
								ev.Index, ev.Total, formatTestStatus("RUN", true), ev.FlowID, ev.TestID, ev.Kind, ev.Name)
						} else {
							a.printf("[%d/%d] %s %-20s %-22s [%s] %s\n",
								ev.Index, ev.Total, formatTestStatus("RUN", tty), ev.FlowID, ev.TestID, ev.Kind, ev.Name)
						}
					case "output":
						if verbose {
							if strings.TrimSpace(ev.Line) != "" {
								a.printf("         | %s\n", ev.Line)
							}
						} else if tty {
							if snip := sanitizeInlineSnippet(ev.Line, 56); snip != "" {
								a.printf("\r\033[K[%d/%d] %s %-20s %-22s \033[2m· %s\033[0m",
									ev.Index, ev.Total, formatTestStatus("RUN", true), ev.FlowID, ev.TestID, snip)
							}
						}
					case "done":
						if ev.Record == nil {
							return
						}
						rec := ev.Record
						prefix := ""
						if tty && !verbose {
							prefix = "\r\033[K"
						}
						a.printf("%s[%d/%d] %s %-20s %-22s (%dms)\n",
							prefix, ev.Index, ev.Total, formatTestStatus(strings.ToUpper(rec.Status), tty), rec.FlowID, rec.TestID, rec.DurationMs)
						if rec.Status == "blocked" && len(rec.BlockedReasons) > 0 {
							a.printf("         blocked: %s\n", strings.Join(rec.BlockedReasons, ", "))
						}
						if rec.Status == "fail" && rec.Output != "" && !verbose {
							a.printf("         %s\n", strings.ReplaceAll(rec.Output, "\n", "\n         "))
						}
					}
				}
			}

			res, err := graphui.RunFlowTests(runCtx, root, opts)
			if err != nil {
				return err
			}
			if a.json {
				if err := a.printJSON(res); err != nil {
					return err
				}
				if res.Failed > 0 || runCtx.Err() != nil {
					return errFailed
				}
				return nil
			}

			if dryRun {
				if len(res.Preview) == 0 {
					a.printf("No tests declared in .loom/flows/*.yaml (%d untested path(s)).\n", res.UntestedPaths)
					return nil
				}
				for _, p := range res.Preview {
					status := "READY"
					if p.Blocked {
						status = "BLOCKED"
					}
					a.printf("%-8s %-20s %-20s [%s] %s\n", status, p.FlowID, p.TestID, p.Kind, p.Name)
					a.printf("         path: %s\n", strings.Join(p.Path, " -> "))
					a.printf("         cmd:  %s\n", p.Command)
					if len(p.BlockedReasons) > 0 {
						a.printf("         blocked: %s\n", strings.Join(p.BlockedReasons, ", "))
					}
				}
				a.printf("\nDry run: %d test(s), %d blocked, %d untested path(s) (nothing executed)\n",
					len(res.Preview), res.Blocked, res.UntestedPaths)
				return nil
			}

			if len(res.Records) == 0 {
				a.printf("No tests declared in .loom/flows/*.yaml (%d untested path(s)).\n", res.UntestedPaths)
				return nil
			}
			a.printf("\nSummary: %d passed, %d failed, %d blocked, %d untested path(s) (%s)\n",
				res.Passed, res.Failed, res.Blocked, res.UntestedPaths, time.Since(runStart).Round(time.Millisecond))
			if runCtx.Err() != nil {
				a.printf("Interrupted: partial results saved to .loom/test-results.json\n")
				return errFailed
			}
			if res.Failed > 0 {
				return errFailed
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "filter tests by kind (unit|integration|ui)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "preview declared tests and prerequisites without executing them")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "stream live test command stdout/stderr lines")
	return cmd
}

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func isTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && (fi.Mode()&os.ModeCharDevice) != 0
}

func sanitizeInlineSnippet(s string, maxLen int) string {
	cleaned := ansiEscapeRe.ReplaceAllString(s, "")
	var b strings.Builder
	b.Grow(len(cleaned))
	lastSpace := true
	for _, r := range cleaned {
		if r == '\t' || r == '\n' || r == '\r' || unicode.IsControl(r) || r == ' ' {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	out := strings.TrimSpace(b.String())
	if maxLen > 0 {
		runes := []rune(out)
		if len(runes) > maxLen {
			if maxLen > 3 {
				out = string(runes[:maxLen-3]) + "..."
			} else {
				out = string(runes[:maxLen])
			}
		}
	}
	return out
}

func formatTestStatus(status string, tty bool) string {
	padded := fmt.Sprintf("%-8s", status)
	if !tty {
		return padded
	}
	switch status {
	case "PASS":
		return "\033[32m" + padded + "\033[0m"
	case "FAIL":
		return "\033[31m" + padded + "\033[0m"
	case "BLOCKED":
		return "\033[33m" + padded + "\033[0m"
	case "RUN":
		return "\033[36m" + padded + "\033[0m"
	default:
		return padded
	}
}
