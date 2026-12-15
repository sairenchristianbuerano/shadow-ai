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
	keyring  func() detect.Keyring
	terminal func(w io.Writer) detect.Terminal
	stateDir func() (string, error)
}

// defaultDeps is the real machine, keychain, terminal and state folder.
func defaultDeps() deps {
	return deps{
		registry: all.Registry,
		machine:  detect.OS,
		keyring:  detect.OSKeyring,
		terminal: detect.OSTerminal,
		stateDir: state.DefaultDir,
	}
}
