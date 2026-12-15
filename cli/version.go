package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

func newVersionCommand(now func() time.Time) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return printVersion(cmd, now())
		},
	}
}

// printVersion prints the build, then the signatures in use and their age. A
// bundle past its age limit gets a warning on stderr.
func printVersion(cmd *cobra.Command, now time.Time) error {
	b, err := loadSignatures(cmd)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprint(cmd.OutOrStdout(), currentBuildInfo().String(), signaturesLine(b, now)); err != nil {
		return err
	}
	warnIfStale(cmd.ErrOrStderr(), b, now)
	return nil
}
