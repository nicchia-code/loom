// Command loom is the CLI for structured, agent-friendly project knowledge.
package main

import (
	"os"

	"github.com/nicchia-code/loom/internal/cli"
)

func main() { os.Exit(cli.Execute()) }
