package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newMigrateCmd builds `netprobe migrate`, running the embedded goose
// migrations (also invoked automatically at startup).
//
// Session 1 wires the command as a skeleton; the embedded-FS goose runner and
// pragma-laden store.Open() land in Phase 3 / Session 7 (issue #3).
func newMigrateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "Apply embedded database migrations (goose up)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(),
				"netprobe migrate: skeleton — implemented in Phase 3 / Session 7 (issue #3)")
			return err
		},
	}
}
