package m365

import (
	"context"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connectors/entra"
)

// Detect finds a Microsoft Graph credential: first in the variables of the
// Entra family (TRUSTABL_ENTRA_*), then in Azure's own variables and the Azure
// CLI's session, as the Entra connector does.
func (c *Connector) Detect(ctx context.Context, env connector.Env) (connector.Availability, error) {
	return entra.FindCredential(ctx, env, "TRUSTABL_ENTRA_")
}
