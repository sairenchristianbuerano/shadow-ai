//go:build live

package google_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/connectors/google"
)

// TestLive_Google reads a real Google Workspace domain, and skips unless these
// are set:
//
//	TRUSTABL_LIVE_GOOGLE_KEY_FILE  the service account's JSON key file
//	TRUSTABL_LIVE_GOOGLE_ADMIN     the admin it acts as
//
// It logs counts and gap names only: no person, app or value.
func TestLive_Google(t *testing.T) {
	path, admin := os.Getenv("TRUSTABL_LIVE_GOOGLE_KEY_FILE"), os.Getenv("TRUSTABL_LIVE_GOOGLE_ADMIN")
	if path == "" || admin == "" {
		t.Skip("set TRUSTABL_LIVE_GOOGLE_KEY_FILE and TRUSTABL_LIVE_GOOGLE_ADMIN to read a real domain")
	}
	key, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the key file: %v", err)
	}
	in := connectortest.Input(map[string]string{"admin_email": admin}, map[string]string{"service_account_key": string(key)})
	in.Now = time.Now().UTC().Truncate(time.Second)
	in.Client = connector.NewClient(connector.ClientOptions{})
	if field, why := connector.CheckSettings(google.New().Info().Spec, in.Settings, in.Credential); why != "" {
		t.Fatalf("%s %s", field, why)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := google.New().Sync(ctx, in)
	if err != nil {
		t.Fatalf("the pass read nothing: %v", connector.ProblemOf(err).Message)
	}
	names := make([]string, 0, len(out.Gaps))
	for _, g := range out.Gaps {
		names = append(names, g.Name+"="+g.Reason)
	}
	t.Logf("read %d records, %d observations, %d not tied to a person, gaps %v", out.Read, len(out.Observations), out.Unattributed, names)
	connectortest.Check(t, google.New().Info(), out)
}
