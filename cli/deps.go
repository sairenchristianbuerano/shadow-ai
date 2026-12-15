package cli

import (
	"io"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connectors/all"
	"github.com/trustabl/shadow-ai/detect"
	"github.com/trustabl/shadow-ai/state"
)

// deps is what the commands read the world with. Tests replace it.
type deps struct {
	registry func() (*connector.Registry, error)
	machine  func() detect.Machine
	// keyring takes true when a person is at the terminal, which gets a
	// longer time limit.
	keyring  func(interactive bool) detect.Keyring
	terminal func(w io.Writer) detect.Terminal
	stateDir func() (string, error)
}

// defaultDeps is the real machine, keychain, terminal and state folder.
func defaultDeps() deps {
	return deps{
		registry: all.Registry,
		machine:  detect.OS,
		keyring:  osKeyring,
		terminal: detect.OSTerminal,
		stateDir: state.DefaultDir,
	}
}

// osKeyring is the OS keychain. A caller with a person at the terminal gets
// the long limit, so the person can answer an unlock dialog.
func osKeyring(interactive bool) detect.Keyring {
	if interactive {
		return detect.NewKeyring(detect.KeyringOptions{Timeout: detect.InteractiveTimeout})
	}
	return detect.OSKeyring()
}
