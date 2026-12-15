//go:build live

package entra_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/connectors/entra"
)

// TestLive_Entra reads a real Entra tenant, and skips unless these are set:
//
//	TRUSTABL_LIVE_ENTRA_TENANT_ID      the tenant's ID or primary domain
//	TRUSTABL_LIVE_ENTRA_CLIENT_ID      the app registration's client ID
//	TRUSTABL_LIVE_ENTRA_CLIENT_SECRET  its client secret
//
// It reads once what a pass would and checks the output is one the report
// accepts. A tenant without Entra ID P1 or P2 passes with the licence gap. It
// logs counts and gap names only: no person, app or value.
func TestLive_Entra(t *testing.T) {
	tenant := os.Getenv("TRUSTABL_LIVE_ENTRA_TENANT_ID")
	client := os.Getenv("TRUSTABL_LIVE_ENTRA_CLIENT_ID")
	secretValue := os.Getenv("TRUSTABL_LIVE_ENTRA_CLIENT_SECRET")
	if tenant == "" || client == "" || secretValue == "" {
		t.Skip("set TRUSTABL_LIVE_ENTRA_TENANT_ID, TRUSTABL_LIVE_ENTRA_CLIENT_ID and TRUSTABL_LIVE_ENTRA_CLIENT_SECRET to read a real tenant")
	}
	settings := map[string]string{"tenant_id": tenant, "client_id": client}
	credential := map[string]string{"client_secret": secretValue}
	if field, why := connector.CheckSettings(entra.New().Info().Spec, settings, credential); why != "" {
		t.Fatalf("%s %s", field, why)
	}
	in := connectortest.Input(settings, credential)
	in.Now = time.Now().UTC().Truncate(time.Second)
	in.Client = connector.NewClient(connector.ClientOptions{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := entra.New().Sync(ctx, in)
	if err != nil {
		t.Fatalf("the pass read nothing: %v", connector.ProblemOf(err).Message)
	}
	names := make([]string, 0, len(out.Gaps))
	for _, g := range out.Gaps {
		names = append(names, g.Name+":"+g.Reason)
	}
	t.Logf("read %d records, %d observations, %d not tied to a person, gaps %v", out.Read, len(out.Observations), out.Unattributed, names)
	connectortest.Check(t, entra.New().Info(), out)
}
