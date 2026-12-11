// Package cli holds the trustabl-discover command tree.
package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

// Exit codes. 1 is never used, so a wrapper can tell these codes from its
// shell's.
const (
	ExitOK    = 0
	ExitError = 2
)

// NewRootCommand builds a fresh command tree on every call.
func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "trustabl-discover",
		Short: "Find the AI agents a company runs",
		Long: "Trustabl Discover finds the AI agents a company runs.\n\n" +
			"This build has one command, version. The discovery commands are not in it yet.",
		// No Args validator here. Cobra's own check for a root command with
		// subcommands rejects an unknown command and names the closest one.
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			showVersion, err := cmd.Flags().GetBool("version")
			if err != nil {
				return err
			}
			if showVersion {
				_, err := fmt.Fprint(cmd.OutOrStdout(), currentBuildInfo().String())
				return err
			}
			return cmd.Help()
		},
	}
	// This hides the completion command. Cobra's hidden __complete commands
	// stay: they only print suggestions and return success.
	root.CompletionOptions.DisableDefaultCmd = true
	root.Flags().Bool("version", false, "print the version and exit")
	root.SetHelpCommand(newHelpCommand(root))
	root.AddCommand(newVersionCommand())
	return root
}

// newHelpCommand replaces cobra's default help command. The default reports
// an unknown topic on stdout with a success code, and it calls os.Exit(1)
// when it cannot write.
func newHelpCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		RunE: func(_ *cobra.Command, args []string) error {
			target, _, err := root.Find(args)
			if err != nil || target == nil {
				return fmt.Errorf("unknown help topic %q", strings.Join(args, " "))
			}
			target.InitDefaultHelpFlag()
			return target.Help()
		},
	}
}

// Run executes the command line and returns the exit code. It does not call
// os.Exit and changes no global state.
//
// Cobra itself exits with code 1 when a Windows program is started by a
// double-click, unless cobra.MousetrapHelpText is empty. The
// trustabl-discover command clears it in its main function. A program that
// calls Run decides this for itself.
func Run(args []string, stdout, stderr io.Writer) int {
	root := NewRootCommand()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.Execute(); err != nil {
		fmt.Fprintf(stderr, "trustabl-discover: %v\n", err)
		fmt.Fprintln(stderr, `Run "trustabl-discover --help" for usage.`)
		return ExitError
	}
	return ExitOK
}
