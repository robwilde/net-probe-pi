package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newDiagnosticsCmd builds `netprobe diagnostics`, the one-shot hardware probe
// that prints a table of link/WAN/speedtest results and persists a row.
//
// Session 1 wires the command as a skeleton; the full end-to-end
// implementation lands in Phase 5 / Session 10 (issue #5), on the Pi.
func newDiagnosticsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "diagnostics",
		Short: "Run one-shot diagnostics (table output) and persist a result",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(),
				"netprobe diagnostics: skeleton — implemented in Phase 5 / Session 10 (issue #5)")
			return err
		},
	}
}
