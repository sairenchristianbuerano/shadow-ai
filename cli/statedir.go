package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/trustabl/shadow-ai/state"
)

// stateFolder is the state folder named by --state-dir, or the default one.
func stateFolder(cmd *cobra.Command, d deps) (string, error) {
	dir, err := cmd.Flags().GetString("state-dir")
	if err != nil || dir != "" {
		return dir, err
	}
	return d.stateDir()
}

// openState opens the state folder named by --state-dir, or the default one,
// and takes its lock. The caller closes it.
func openState(cmd *cobra.Command, d deps) (*state.State, error) {
	dir, err := stateFolder(cmd, d)
	if err != nil {
		return nil, err
	}
	st, err := state.Open(dir)
	if errors.Is(err, state.ErrLocked) {
		return nil, fmt.Errorf("another run is using the state folder %s. Wait for it to end, or pass --state-dir with another folder", dir)
	}
	return st, err
}
