//go:build live

package okta_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/connectors/okta"
)

// TestLive_Okta reads a real Okta org, and skips unless these are set:
//
//	TRUSTABL_LIVE_OKTA_DOMAIN            the org's domain, such as acme.okta.com
//	TRUSTABL_LIVE_OKTA_CLIENT_ID         the API service app's client ID, with
//	TRUSTABL_LIVE_OKTA_PRIVATE_KEY_FILE  its private key in PEM
//	TRUSTABL_LIVE_OKTA_KEY_ID            the key's kid, if the app has several keys
//	TRUSTABL_LIVE_OKTA_API_TOKEN         or an API token instead of the key
//
// It reads once, as a pass would, and checks the output. It logs counts and gap
// names only: no person, app or value.
func TestLive_Okta(t *testing.T) {
	domain := os.Getenv("TRUSTABL_LIVE_OKTA_DOMAIN")
	if domain == "" {
		t.Skip("set TRUSTABL_LIVE_OKTA_DOMAIN and a credential to read a real Okta org")
	}
	in := connectortest.Input(map[string]string{"domain": domain}, map[string]string{})
	in.Now = time.Now().UTC().Truncate(time.Second)
	in.Client = connector.NewClient(connector.ClientOptions{})
	if v := os.Getenv("TRUSTABL_LIVE_OKTA_CLIENT_ID"); v != "" {
		in.Settings["client_id"] = v
	}
	if v := os.Getenv("TRUSTABL_LIVE_OKTA_KEY_ID"); v != "" {
		in.Settings["key_id"] = v
	}
	if path := os.Getenv("TRUSTABL_LIVE_OKTA_PRIVATE_KEY_FILE"); path != "" {
		pemText, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading the key file: %v", err)
		}
		in.Credential["private_key"] = string(pemText)
	} else if v := os.Getenv("TRUSTABL_LIVE_OKTA_API_TOKEN"); v != "" {
		in.Credential["api_token"] = v
	} else {
		t.Skip("set TRUSTABL_LIVE_OKTA_PRIVATE_KEY_FILE or TRUSTABL_LIVE_OKTA_API_TOKEN")
	}
	if field, why := connector.CheckSettings(okta.New().Info().Spec, in.Settings, in.Credential); why != "" {
		t.Fatalf("%s %s", field, why)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := okta.New().Sync(ctx, in)
	if err != nil {
		t.Fatalf("the pass read nothing: %v", connector.ProblemOf(err).Message)
	}
	names := make([]string, 0, len(out.Gaps))
	for _, g := range out.Gaps {
		names = append(names, g.Name)
	}
	t.Logf("read %d records, %d observations, %d not tied to a person, gaps %v", out.Read, len(out.Observations), out.Unattributed, names)
	connectortest.Check(t, okta.New().Info(), out)
}
