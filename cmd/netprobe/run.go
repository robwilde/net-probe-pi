package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newRunCmd builds `netprobe run`, the kiosk entrypoint that owns tty1 under
// systemd (§12).
//
// Session 1 (Phase 1, issue #1) deliverable: a cross-compiled binary that
// greets on the panel, proving the toolchain-free `scp` deploy loop. The
// Bubble Tea program (boot + dashboard models) replaces this body in Phases
// 6 and 8 (issues #6 and #8).
func newRunCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "run",
		Short: "Run the kiosk dashboard (owns tty1 under systemd)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Hello from NetProbe\nversion: %s\n", version)
			return err
		},
	}
}
