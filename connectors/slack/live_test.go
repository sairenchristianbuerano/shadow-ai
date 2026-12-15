//go:build live

package slack_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/trustabl/shadow-ai/connector"
	"github.com/trustabl/shadow-ai/connector/connectortest"
	"github.com/trustabl/shadow-ai/connectors/slack"
)

// TestLive_Slack reads a real Slack organization, and skips unless
// TRUSTABL_LIVE_SLACK_TOKEN holds an org Owner's user token. A workspace below
// the Enterprise plan passes with both gaps. It logs counts and gap names only.
func TestLive_Slack(t *testing.T) {
	tok := os.Getenv("TRUSTABL_LIVE_SLACK_TOKEN")
	if tok == "" {
		t.Skip("set TRUSTABL_LIVE_SLACK_TOKEN to read a real Slack organization")
	}
	in := connector.Input{
		Settings:   map[string]string{},
		Credential: map[string]string{"token": tok},
		Now:        time.Now().UTC().Truncate(time.Second),
		Client:     connector.NewClient(connector.ClientOptions{}),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := slack.New().Sync(ctx, in)
	if err != nil {
		t.Fatalf("the pass read nothing: %v", connector.ProblemOf(err).Message)
	}
	connectortest.Check(t, slack.New().Info(), out)
	names := make([]string, 0, len(out.Gaps))
	for _, g := range out.Gaps {
		names = append(names, g.Name+" ("+g.Reason+")")
	}
	t.Logf("read %d records, %d observations, %d not tied to a person, gaps %v", out.Read, len(out.Observations), out.Unattributed, names)
}
