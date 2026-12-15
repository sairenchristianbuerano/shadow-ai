package copilotstudio

import (
	"context"
	"strings"

	"github.com/trustabl/shadow-ai/connector"
)

// The shared Microsoft Entra variables, which Agent 365 reads too. The
// connector's own TRUSTABL_COPILOT_STUDIO_* variables and the keychain are read
// by the detection layer, not here.
const (
	envTenant = "TRUSTABL_ENTRA_TENANT_ID"
	envClient = "TRUSTABL_ENTRA_CLIENT_ID"
	envSecret = "TRUSTABL_ENTRA_CLIENT_SECRET"
)

// Detect reads the shared Entra variables and nothing else: no az token (one
// token is needed for each resource, the Power Platform API and every Dataverse
// environment, so a CLI session does not stand in), and no call to Microsoft.
// The tenant and the client id are settings; a client secret is the
// credential. A secret alone reads Dataverse, so the pass still asks for its
// environments. Neither the variables' values nor their absence is an error.
func (c *Connector) Detect(_ context.Context, env connector.Env) (connector.Availability, error) {
	tenant, _ := env.Getenv(envTenant)
	client, _ := env.Getenv(envClient)
	secret, _ := env.Getenv(envSecret)
	tenant, client = strings.TrimSpace(tenant), strings.TrimSpace(client)
	if tenant == "" || client == "" {
		return connector.Availability{}, nil
	}
	a := connector.Availability{
		Detected: true,
		Signals:  []connector.Probe{{Kind: connector.ProbeEnv, Name: envTenant}},
		Settings: map[string]string{"tenant_id": tenant, "client_id": client},
	}
	if secret = strings.TrimSpace(secret); secret != "" {
		a.Credential = map[string]string{"client_secret": secret}
		a.From = envSecret
	}
	return a, nil
}
