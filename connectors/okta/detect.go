package okta

import (
	"context"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connectors/internal/idkit"
)

// configFile is the Okta CLI's configuration, as a probe names it.
const configFile = "~/.okta/okta.yaml"

// Detect finds an API token in the Okta SDKs' own variables, or in the Okta
// CLI's configuration. It reads no variable of this connector's own: the detect
// package does. With a client it asks Okta who the token belongs to, and
// nothing it answers is kept.
func (c *Connector) Detect(ctx context.Context, env connector.Env) (connector.Availability, error) {
	info := c.Info()
	orgURL, token, from := vendorVariables(env)
	if token == "" {
		orgURL, token, from = cliConfig(env)
	}
	if token == "" {
		return connector.Availability{}, nil
	}
	settings := idkit.Checked(info.Spec.Settings, map[string]string{"domain": domainOf(orgURL)})
	cred := idkit.Checked(idkit.FormFields(info, "api_token"), map[string]string{"api_token": token})
	// An address setting always comes with its credential, or the credential is
	// left out: a token must never be sent to an address it was not meant for.
	if settings["domain"] == "" || !idkit.Complete(idkit.FormFields(info, "api_token"), cred) {
		return connector.Availability{}, nil
	}
	av := idkit.Found(settings, cred, from)
	if env.Client == nil {
		return av, nil
	}
	return idkit.Validate(env, av, whoami(ctx, env.Client, settings["domain"], cred["api_token"]))
}

// vendorVariables reads the Okta SDKs' variables.
func vendorVariables(env connector.Env) (orgURL, token, from string) {
	orgURL, _ = idkit.Lookup(env, idkit.Var{Name: "OKTA_CLIENT_ORGURL"})
	token, from = idkit.Lookup(env, idkit.Var{Name: "OKTA_CLIENT_TOKEN"})
	if orgURL == "" {
		return "", "", ""
	}
	return orgURL, token, from
}

// cliConfig reads the orgUrl and token lines of the Okta CLI's configuration.
// The file is small and flat, so a few lines of code read it, with no YAML
// package.
func cliConfig(env connector.Env) (orgURL, token, from string) {
	b, err := env.ReadFile(filepath.Join(env.Home, ".okta", "okta.yaml"))
	if err != nil {
		return "", "", ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		switch strings.TrimSpace(key) {
		case "orgUrl":
			orgURL = value
		case "token":
			token = value
		}
	}
	if orgURL == "" || token == "" {
		return "", "", ""
	}
	return orgURL, token, configFile
}

// domainOf is the host of an org URL, in lower case, or "" for anything that is
// not an https URL with a host alone.
func domainOf(orgURL string) string {
	u, err := url.Parse(orgURL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Host)
}

// whoami asks Okta for the user the token acts as.
func whoami(ctx context.Context, client *connector.Client, domain, token string) error {
	u, err := client.BaseURL("https://" + domain)
	if err != nil {
		return err
	}
	var user map[string]any
	_, err = client.GetJSON(ctx, connector.Request{
		URL:      u.String() + "/api/v1/users/me",
		Template: "/api/v1/users/me",
		API:      api,
		Header:   http.Header{"Authorization": {"SSWS " + token}},
	}, &user)
	return err
}
