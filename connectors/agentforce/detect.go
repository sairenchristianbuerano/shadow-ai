package agentforce

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connectors/internal/platform"
)

// detectTimeout bounds the Salesforce CLI's answer.
const detectTimeout = 20 * time.Second

// Detect reads the Salesforce CLI's session, when there is one: the access
// token and the instance of the org the CLI is signed in to. It reads no
// variable of the connector's own, which the detection layer reads, and it
// never calls Salesforce. A CLI that is missing, signed out or answers in a
// shape this does not know gives no credential and no error.
func (c *Connector) Detect(ctx context.Context, env connector.Env) (connector.Availability, error) {
	ctx, cancel := context.WithTimeout(ctx, detectTimeout)
	defer cancel()
	raw, err := env.Command(ctx, "sf", "org", "display", "--json")
	if err != nil {
		return connector.Availability{}, nil
	}
	var res struct {
		Status int `json:"status"`
		Result struct {
			AccessToken string `json:"accessToken"`
			InstanceURL string `json:"instanceUrl"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &res) != nil || res.Status != 0 {
		return connector.Availability{}, nil
	}
	token := strings.TrimSpace(res.Result.AccessToken)
	instance := strings.TrimRight(strings.TrimSpace(res.Result.InstanceURL), "/")
	u, err := url.Parse(instance)
	if token == "" || err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return connector.Availability{}, nil
	}
	// The token is sent to the instance: only a Salesforce host over https, or
	// a test's plain host.
	if !(u.Scheme == "https" && salesforceHost(u.Hostname())) && !platform.PlainAllowed(env.Client) {
		return connector.Availability{}, nil
	}
	return connector.Availability{
		Detected:   true,
		Credential: map[string]string{"access_token": token},
		From:       "sf org display",
		Settings:   map[string]string{"my_domain_url": instance},
	}, nil
}
