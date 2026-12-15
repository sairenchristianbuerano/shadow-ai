package endpoint

import (
	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
)

// Finding is one product the bundle matched on this machine, with the
// evidence that shows it.
type Finding struct {
	Product  *signatures.Product
	Version  string          // "" when no version was read
	Home     *Home           // the home it sits in; nil when machine-wide
	Evidence schema.Evidence // paths in report form
}
