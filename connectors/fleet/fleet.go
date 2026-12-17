package fleet

import (
	"net/url"
	"strings"
	"unicode"

	"github.com/trustabl/shadow-ai/connector"
)

const (
	id        = "fleet"
	apiName   = "fleet"
	hostsPath = "/api/v1/fleet/hosts"
)

// maxToken is the longest token the connector takes, in bytes.
const maxToken = 4096

// fleetConnector reads one Fleet server.
type fleetConnector struct{}

// Info describes the connector.
func (fleetConnector) Info() connector.Info {
	return connector.Info{
		ID:       id,
		Name:     "Fleet",
		Roles:    []connector.Role{connector.RoleFound},
		Category: connector.CategoryDevice,
		Free:     true,
		Mode:     connector.ModeSnapshot,
		Tested:   connector.Tested{Date: "2026-12-17", Tenant: connector.TenantSelfHosted},
		Spec: connector.Spec{
			Settings: []connector.Field{
				{Name: "url", Required: true, Check: checkURL},
			},
			Credentials: []connector.CredentialForm{{
				Name:   "api_token",
				Fields: []connector.Field{{Name: "token", Required: true, Check: checkToken}},
			}},
			AddressSettings: []string{"url"},
			Requirements:    []string{"A Fleet server, free or Premium"},
			Permissions:     []string{"An API-only user with the Observer role, global or on a team"},
		},
		Probes: []connector.Probe{
			{Kind: connector.ProbeFile, Name: "~/.fleet/config"},
			{Kind: connector.ProbeCommand, Name: "fleetctl"},
		},
		Gaps:    []string{"agent-parts", "mcp-configs", "processes"},
		Budgets: []connector.Budget{{API: apiName, Requests: 5000}},
	}
}

// checkURL says what is wrong with the Fleet address. It never repeats it.
func checkURL(v string) string {
	if v == "" {
		return "must not be empty"
	}
	if strings.ContainsAny(v, "?#") {
		return "must not hold a query or fragment"
	}
	for _, r := range v {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "must not hold spaces or control characters"
		}
	}
	u, err := url.Parse(v)
	if err != nil {
		return "is not a valid address"
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "must start with https:// or http://"
	}
	if u.Host == "" || u.Hostname() == "" {
		return "must name a host"
	}
	if u.User != nil {
		return "must not hold a user name or password"
	}
	return ""
}

// checkToken says what is wrong with the API token. It never repeats it.
func checkToken(v string) string {
	if v == "" {
		return "must not be empty"
	}
	if len(v) > maxToken {
		return "is too long"
	}
	for _, r := range v {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "must be one line with no spaces"
		}
	}
	return ""
}
