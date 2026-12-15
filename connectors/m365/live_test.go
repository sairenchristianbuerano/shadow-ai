//go:build live

package m365_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/connectors/m365"
)

// TestLive_M365 reads a real Microsoft 365 tenant, and skips unless these are
// set:
//
//	TRUSTABL_LIVE_M365_TENANT_ID      the tenant's ID or primary domain
//	TRUSTABL_LIVE_M365_CLIENT_ID      the app registration's client ID
//	TRUSTABL_LIVE_M365_CLIENT_SECRET  its client secret
//
// It reads once what a pass would and checks the output is one the report
// accepts. It logs counts and gap names only: no app, team or value.
func TestLive_M365(t *testing.T) {
	tenant := os.Getenv("TRUSTABL_LIVE_M365_TENANT_ID")
	client := os.Getenv("TRUSTABL_LIVE_M365_CLIENT_ID")
	value := os.Getenv("TRUSTABL_LIVE_M365_CLIENT_SECRET")
	if tenant == "" || client == "" || value == "" {
		t.Skip("set TRUSTABL_LIVE_M365_TENANT_ID, TRUSTABL_LIVE_M365_CLIENT_ID and TRUSTABL_LIVE_M365_CLIENT_SECRET to read a real tenant")
	}
	settings := map[string]string{"tenant_id": tenant, "client_id": client}
	credential := map[string]string{"client_secret": value}
	if field, why := connector.CheckSettings(m365.New().Info().Spec, settings, credential); why != "" {
		t.Fatalf("%s %s", field, why)
	}
	in := connectortest.Input(settings, credential)
	in.Now = time.Now().UTC().Truncate(time.Second)
	in.Client = connector.NewClient(connector.ClientOptions{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := m365.New().Sync(ctx, in)
	if err != nil {
		t.Fatalf("the pass read nothing: %v", connector.ProblemOf(err).Message)
	}
	names := make([]string, 0, len(out.Gaps))
	for _, g := range out.Gaps {
		names = append(names, g.Name+":"+g.Reason)
	}
	t.Logf("read %d records, %d observations, gaps %v", out.Read, len(out.Observations), names)
	connectortest.Check(t, m365.New().Info(), out)
}
