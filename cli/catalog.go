package cli

import (
	"fmt"
	"io"
	"sort"

	"github.com/trustabl/shadow-ai/code"
	"github.com/trustabl/shadow-ai/connector"
)

// codeScanInfo describes the code scan, which runs in this program rather
// than as a connector. Its Tested value is the one its report entry uses.
func codeScanInfo() connector.Info {
	return connector.Info{
		ID:       code.ConnectorID,
		Name:     "Code scan",
		Roles:    []connector.Role{connector.RoleFound, connector.RoleIdentity, connector.RoleAccess, connector.RoleRisk},
		Category: connector.CategoryCode,
		Free:     true,
		Mode:     connector.ModeSnapshot,
	}
}

// endpointScanInfo describes the scan of this machine. Its Tested value is
// the one its report entry uses.
func endpointScanInfo() connector.Info {
	return connector.Info{
		ID:       endpointID,
		Name:     "This machine",
		Roles:    []connector.Role{connector.RoleFound, connector.RoleIdentity, connector.RoleAccess, connector.RoleControl},
		Category: connector.CategoryEndpoint,
		Free:     true,
		Mode:     connector.ModeSnapshot,
	}
}

// catalog is every source this build knows: the registry's connectors and the
// two scans, in id order. A nil registry gives the scans only.
func catalog(reg *connector.Registry) []connector.Info {
	infos := []connector.Info{codeScanInfo(), endpointScanInfo()}
	if reg != nil {
		for _, c := range reg.All() {
			infos = append(infos, c.Info())
		}
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].ID < infos[j].ID })
	return infos
}

// untestedNotice tells a person that the source that just ran has never run
// against a real account, and how to send feedback. A source tested live gets
// no notice.
func untestedNotice(w io.Writer, info connector.Info) {
	if info.Tested.Live() {
		return
	}
	fmt.Fprintf(w, "%s: %s. Tell us how it went: trustabl-discover feedback %s\n", info.ID, connector.UntestedLabel, info.ID)
}
