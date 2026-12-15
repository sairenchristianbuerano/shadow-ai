package cli

import "github.com/spf13/cobra"

// sourceFlags are the flags that choose which sources a survey or a run uses.
type sourceFlags struct {
	yes        bool
	only, skip []string
}

func addSourceFlags(cmd *cobra.Command, f *sourceFlags) {
	cmd.Flags().BoolVar(&f.yes, "yes", false, "no prompts; a borrowed credential is used only for a source named with --only")
	cmd.Flags().StringSliceVar(&f.only, "only", nil, "use only these sources, named by `IDS`")
	cmd.Flags().StringSliceVar(&f.skip, "skip", nil, "leave out these sources, named by `IDS`")
}
