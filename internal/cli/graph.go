package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/nicchia-code/loom/internal/graphui"
)

func newGraphCmd(a *app) *cobra.Command {
	var (
		host   string
		port   int
		noOpen bool
	)
	cmd := &cobra.Command{
		Use:   "graph",
		Short: "Open an interactive n8n-style visual graph of nodes, code data, requirements and risks",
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
	return cmd
}
