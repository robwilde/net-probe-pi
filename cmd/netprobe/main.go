// Command netprobe is the single static binary for the NetProbe Pi kiosk.
//
// It exposes four cobra subcommands — run, diagnostics, migrate, version —
// and, per the project plan (§4), all constructor wiring lives in this file.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// version is stamped at build time via -ldflags "-X main.version=$(VERSION)"
// (see the Makefile, §10). It defaults to "dev" for un-stamped local builds
// and feeds both `netprobe version` and the boot banner.
var version = "dev"

// newRootCmd assembles the command tree. Wiring stays here so the whole CLI
// surface is visible in one place (the plan's "no DI container" convention).
func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "netprobe",
		Short:         "NetProbe Pi — ONT/NBN network-test kiosk",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(
		newRunCmd(),
		newDiagnosticsCmd(),
		newMigrateCmd(),
		newVersionCmd(),
	)
	return root
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "netprobe:", err)
		os.Exit(1)
	}
}
